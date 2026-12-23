package support

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"account-service/internal/account"
	"account-service/internal/auth"
	"account-service/internal/httpapi"
	"account-service/internal/postgres"
)

// API is a running API and a client for it.
type API struct {
	// User is the ID of the caller. Empty means not signed in.
	User string

	t   *testing.T
	url string
}

// Response is the answer to one request.
type Response struct {
	Status int
	Header http.Header
	Body   string
}

// StartAPI starts the API with a database of its own. The caller is the user
// anna until the test changes User.
func StartAPI(t *testing.T) *API {
	t.Helper()
	pool := Database(t)
	return Serve(t, httpapi.Options{Accounts: account.NewService(postgres.NewStore(pool)), Ready: pool.Ping})
}

// Serve starts the API with these options. Sign-in and logging have defaults
// that fit most tests.
func Serve(t *testing.T, options httpapi.Options) *API {
	t.Helper()
	if options.Authenticator == nil {
		options.Authenticator = userHeader{}
	}
	if options.Logger == nil {
		options.Logger = slog.New(slog.DiscardHandler)
	}
	server := httptest.NewServer(httpapi.New(options))
	t.Cleanup(server.Close)
	return &API{User: "anna", t: t, url: server.URL}
}

// userHeader signs a request in as the user in its X-Test-User header. The name
// in Keycloak is the one in X-Test-Name. As there, the user name is an e-mail
// address.
type userHeader struct{}

func (userHeader) Authenticate(r *http.Request) (auth.Caller, error) {
	id := r.Header.Get("X-Test-User")
	if id == "" {
		return auth.Caller{}, auth.ErrUnauthenticated
	}
	return auth.Caller{ID: id, Name: r.Header.Get("X-Test-Name"), Username: id + "@example.com", Client: "mobile-app"}, nil
}

// Send sends a request with a JSON body. Headers are names followed by values.
func (a *API) Send(method, path, body string, headers ...string) Response {
	a.t.Helper()
	request, err := http.NewRequest(method, a.url+path, strings.NewReader(body))
	if err != nil {
		a.t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Test-User", a.User)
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

// WantBody sends a request and checks the whole answer, which has status 200.
func (a *API) WantBody(method, path, body, want string, headers ...string) {
	a.t.Helper()
	if got := a.Send(method, path, body, headers...); got.Status != http.StatusOK || got.Body != want {
		a.t.Errorf("%s %s = %d %s, want 200 %s", method, path, got.Status, got.Body, want)
	}
}

// WantError sends a request that must be refused with this status and code.
func (a *API) WantError(status int, code, method, path, body string) {
	a.t.Helper()
	got := a.Send(method, path, body)
	var answer struct{ Code, Message string }
	if err := json.Unmarshal([]byte(got.Body), &answer); err != nil {
		a.t.Fatalf("%s %s: the answer is not a JSON object: %s", method, path, got.Body)
	}
	if got.Status != status || answer.Code != code || answer.Message == "" {
		a.t.Errorf("%s %s = %d %s, want %d %s", method, path, got.Status, got.Body, status, code)
	}
}
