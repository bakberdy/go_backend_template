package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"account-service/internal/account"
	"account-service/internal/auth"
	"account-service/internal/httpapi"
	"account-service/test/support"
)

// serveFake starts the API without a database. The user anna has a profile.
func serveFake(t *testing.T, change ...func(*httpapi.Options)) *support.API {
	t.Helper()
	store := &support.FakeStore{Profiles: map[string]account.Profile{"anna": {DisplayName: "Anna"}}}
	options := httpapi.Options{Accounts: account.NewService(store)}
	for _, apply := range change {
		apply(&options)
	}
	return support.Serve(t, options)
}

// TestEveryAddressNeedsSignIn tries every address with and without it.
func TestEveryAddressNeedsSignIn(t *testing.T) {
	t.Parallel()
	api := serveFake(t)
	for _, route := range []struct{ method, path, body string }{
		{"GET", "/profile", ""},
		{"PUT", "/profile", `{"display_name":"Anya"}`},
	} {
		api.User = "anna"
		if got := api.Send(route.method, route.path, route.body); got.Status != http.StatusOK {
			t.Errorf("%s %s = %d %s, want 200", route.method, route.path, got.Status, got.Body)
		}
		api.User = ""
		api.WantError(401, "unauthenticated", route.method, route.path, route.body)
	}
}

func TestUnknownAddress(t *testing.T) {
	t.Parallel()
	api := serveFake(t)
	for _, path := range []string{"/", "/profile/anna", "/admin/profile", "/internal/profile"} {
		if got := api.Send("GET", path, "").Status; got != http.StatusNotFound {
			t.Errorf("unknown address %s = %d, want 404", path, got)
		}
	}
	if got := api.Send("DELETE", "/profile", "").Status; got != http.StatusMethodNotAllowed {
		t.Errorf("unknown method = %d, want 405", got)
	}
}

func TestRequestsFromOtherSitesAreRefused(t *testing.T) {
	t.Parallel()
	api := serveFake(t)
	const profile = `{"display_name":"Anya"}`
	got := api.Send("PUT", "/profile", profile, "Sec-Fetch-Site", "cross-site", "Origin", "https://evil.example")
	if got.Status != http.StatusForbidden {
		t.Errorf("request of another site = %d, want 403", got.Status)
	}
	if got := api.Send("PUT", "/profile", profile); got.Status != http.StatusOK {
		t.Errorf("request of an app = %d, want 200", got.Status)
	}
}

func TestTheDatabaseHasATimeLimit(t *testing.T) {
	for _, r := range []*http.Request{
		httptest.NewRequest("GET", "/profile", nil),
		httptest.NewRequest("PUT", "/profile", strings.NewReader(`{"display_name":"Anya"}`)),
	} {
		store := &support.FakeStore{}
		logged(r, httpapi.Options{Accounts: account.NewService(store), Authenticator: auth.NoAuth{}})
		if !store.Limited {
			t.Errorf("%s: a database that hangs holds the request forever", r.Method)
		}
	}
}
