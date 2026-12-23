package support

import (
	"cmp"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"user-group-service/internal/auth"
	"user-group-service/internal/group"
	"user-group-service/internal/httpapi"
	"user-group-service/internal/postgres"
)

// API is a running API and a client for it.
type API struct {
	// Roles of the caller, separated by commas. Empty means not signed in.
	Roles string
	// Pool is the database of StartAPI.
	Pool *pgxpool.Pool

	t   *testing.T
	url string
}

// Response is the answer to one request.
type Response struct {
	Status int
	Header http.Header
	Body   string
}

// StartAPI starts the API with a database of its own. The caller is an editor
// and a service until the test changes Roles.
func StartAPI(t *testing.T, change ...func(*httpapi.Options)) *API {
	t.Helper()
	pool := Database(t)
	options := httpapi.Options{Groups: group.NewService(postgres.NewStore(pool)), Ready: pool.Ping}
	for _, apply := range change {
		apply(&options)
	}
	api := Serve(t, options)
	api.Pool = pool
	return api
}

// Serve starts the API with these options. Sign-in and logging have defaults
// that fit most tests.
func Serve(t *testing.T, options httpapi.Options) *API {
	t.Helper()
	if options.Authenticator == nil {
		options.Authenticator = roleHeader{}
	}
	if options.Logger == nil {
		options.Logger = slog.New(slog.DiscardHandler)
	}
	server := httptest.NewServer(httpapi.New(options))
	t.Cleanup(server.Close)
	return &API{Roles: "editor,group-reader", t: t, url: server.URL}
}

// roleHeader signs a request in with the roles of its X-Test-Roles header. The
// application is test-service, or the one in X-Test-Client. The caller has a
// second factor, unless the request has the header X-Test-Password-Only.
type roleHeader struct{}

func (roleHeader) Authenticate(r *http.Request) (auth.Caller, error) {
	roles := r.Header.Get("X-Test-Roles")
	if roles == "" {
		return auth.Caller{}, auth.ErrUnauthenticated
	}
	client := cmp.Or(r.Header.Get("X-Test-Client"), "test-service")
	return auth.Caller{
		ID:           "u-1",
		Name:         "Test Person",
		Client:       client,
		Roles:        strings.Split(roles, ","),
		SecondFactor: r.Header.Get("X-Test-Password-Only") == "",
	}, nil
}

// Send sends a request. The body is JSON unless a header says otherwise;
// headers are names followed by values.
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
	return a.answer(status, method+" "+path, a.Send(method, path, body))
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

// CreateGroup creates an empty group.
func (a *API) CreateGroup(key string) {
	a.t.Helper()
	a.Want(http.StatusCreated, "POST", "/admin/groups", `{"key":"`+key+`","name":"Group"}`)
}

// Upload uploads a member file, checks the status and returns the answer.
func (a *API) Upload(status int, key, mode, file string) map[string]any {
	a.t.Helper()
	path := "/admin/groups/" + key + "/imports?mode=" + mode
	return a.answer(status, "POST "+path, a.Send("POST", path, file, "Content-Type", "text/plain"))
}

// ConfirmPath is where an upload is confirmed.
func ConfirmPath(upload map[string]any) string {
	return "/admin/groups/" + upload["group_key"].(string) + "/imports/" + upload["id"].(string) + "/confirm"
}

// Load uploads a member file and confirms it.
func (a *API) Load(key, mode, file string) {
	a.t.Helper()
	a.Want(http.StatusOK, "POST", ConfirmPath(a.Upload(http.StatusCreated, key, mode, file)), "")
}

func (a *API) answer(status int, request string, response Response) map[string]any {
	a.t.Helper()
	if response.Status != status {
		a.t.Fatalf("%s = %d, want %d: %s", request, response.Status, status, response.Body)
	}
	var answer map[string]any
	if err := json.Unmarshal([]byte(response.Body), &answer); err != nil {
		a.t.Fatalf("%s: the answer is not a JSON object: %s", request, response.Body)
	}
	return answer
}
