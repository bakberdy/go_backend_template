package support

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"feature-toggle-service/internal/auth"
	"feature-toggle-service/internal/httpapi"
	"feature-toggle-service/internal/postgres"
	"feature-toggle-service/internal/toggle"
)

// API is a running API and a client for it.
type API struct {
	// Roles of the caller, separated by commas. Empty means not signed in.
	Roles string
	// Pool is the database of StartAPI, and Groups its user group service.
	Pool   *pgxpool.Pool
	Groups *FakeGroups

	t   *testing.T
	url string
}

// Response is the answer to one request.
type Response struct {
	Status int
	Header http.Header
	Body   string
}

// StartAPI starts the API with a database of its own, the category seasonal and
// the groups testers and beta. The caller is an editor and a service until the
// test changes Roles.
func StartAPI(t *testing.T) *API {
	t.Helper()
	pool := Database(t)
	groups := &FakeGroups{Groups: []string{"testers", "beta"}, Members: map[string][]string{"anna": {"testers"}}}
	service := toggle.NewService(postgres.NewStore(pool), groups, slog.New(slog.DiscardHandler))
	if err := service.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	api := Serve(t, httpapi.Options{Toggles: service})
	api.Pool, api.Groups = pool, groups
	api.Want(http.StatusCreated, "POST", "/admin/categories", `{"key":"seasonal","name":"Seasonal"}`)
	return api
}

// Serve starts the API with these options. Sign-in and logging have defaults
// that fit most tests.
func Serve(t *testing.T, options httpapi.Options) *API {
	t.Helper()
	if options.Authenticator == nil {
		options.Authenticator = roleHeader{}
	}
	if options.AppAuthenticator == nil {
		options.AppAuthenticator = auth.DebugUser{}
	}
	if options.Logger == nil {
		options.Logger = slog.New(slog.DiscardHandler)
	}
	server := httptest.NewServer(httpapi.New(options))
	t.Cleanup(server.Close)
	return &API{Roles: "editor,toggle-reader", t: t, url: server.URL}
}

// roleHeader signs a request in with the roles of its X-Test-Roles header. The
// person is Test Person, or the one in X-Test-Name. The caller has a second
// factor, unless the request has the header X-Test-Password-Only.
type roleHeader struct{}

func (roleHeader) Authenticate(r *http.Request) (auth.Caller, error) {
	roles := r.Header.Get("X-Test-Roles")
	if roles == "" {
		return auth.Caller{}, auth.ErrUnauthenticated
	}
	name := cmp.Or(r.Header.Get("X-Test-Name"), "Test Person")
	return auth.Caller{
		ID:           "id of " + name,
		Name:         name,
		Roles:        strings.Split(roles, ","),
		SecondFactor: r.Header.Get("X-Test-Password-Only") == "",
	}, nil
}

// Send sends a request with a JSON body. Headers are names followed by values.
func (a *API) Send(method, path, body string, headers ...string) Response {
	a.t.Helper()
	request, err := http.NewRequest(method, a.url+path, strings.NewReader(body))
	if err != nil {
		a.t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Test-Roles", a.Roles)
	for i := 0; i < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		a.t.Fatal(err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		a.t.Fatal(err)
	}
	return Response{response.StatusCode, response.Header, strings.TrimSuffix(string(data), "\n")}
}

// Want sends a request, checks the status and returns the JSON answer.
func (a *API) Want(status int, method, path, body string) map[string]any {
	a.t.Helper()
	response := a.Send(method, path, body)
	if response.Status != status {
		a.t.Fatalf("%s %s = %d, want %d: %s", method, path, response.Status, status, response.Body)
	}
	var answer map[string]any
	if err := json.Unmarshal([]byte(response.Body), &answer); err != nil {
		a.t.Fatalf("%s %s: the answer is not a JSON object: %s", method, path, response.Body)
	}
	return answer
}

// WantError is Want for a refused request; it also checks the error code.
func (a *API) WantError(status int, code, method, path, body string) map[string]any {
	a.t.Helper()
	answer := a.Want(status, method, path, body)
	if answer["code"] != code {
		a.t.Fatalf("%s %s code = %v, want %s", method, path, answer["code"], code)
	}
	return answer
}

// WantBody checks a whole answer with status 200.
func (a *API) WantBody(path, body string) {
	a.t.Helper()
	if got := a.Send("GET", path, ""); got.Status != http.StatusOK || got.Body != body {
		a.t.Errorf("GET %s = %d %s, want 200 %s", path, got.Status, got.Body, body)
	}
}

// AppValues returns what the apps get. The user may be empty.
func (a *API) AppValues(userID, platform, version string) Response {
	a.t.Helper()
	return a.Send("GET", "/feature-toggles", "", "X-Debug-User-Id", userID, "X-Platform", platform, "X-App-Version", version)
}

// CreateToggle creates a bool toggle that is off by default and has these rules.
func (a *API) CreateToggle(name, rules string) {
	a.t.Helper()
	a.Want(http.StatusCreated, "POST", "/admin/feature-toggles", ToggleBody(name, rules, 0))
}

// ToggleBody is the body that saves the toggle of CreateToggle.
func ToggleBody(name, rules string, basedOn int) string {
	return fmt.Sprintf(`{"name":%q,"category":"seasonal","type":"bool","default":false,"rules":%s,"owner":"mobile","based_on_revision":%d}`,
		name, rules, basedOn)
}
