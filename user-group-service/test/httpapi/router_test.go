package httpapi_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"user-group-service/internal/group"
	"user-group-service/internal/httpapi"
	"user-group-service/test/support"
)

// serveFake starts the API without a database. It has the group testers.
func serveFake(t *testing.T, change ...func(*httpapi.Options)) *support.API {
	t.Helper()
	store := &support.FakeStore{Current: group.Group{Key: "testers"}}
	options := httpapi.Options{Groups: group.NewService(store)}
	for _, apply := range change {
		apply(&options)
	}
	return support.Serve(t, options)
}

// TestRoles tries every address with every role, and with a password alone.
func TestRoles(t *testing.T) {
	t.Parallel()
	const (
		people   = "viewer editor publisher"
		editors  = "editor publisher"
		services = "group-reader"
	)
	for _, production := range []bool{false, true} {
		writers := editors
		if production {
			writers = "publisher"
		}
		api := serveFake(t, func(o *httpapi.Options) { o.Production = production })
		for _, route := range []struct{ method, path, allowed string }{
			{"GET", "/admin/groups", people},
			{"POST", "/admin/groups", writers},
			{"GET", "/admin/groups/testers", people},
			{"PUT", "/admin/groups/testers", writers},
			{"POST", "/admin/groups/testers/archive", writers},
			{"GET", "/admin/groups/testers/history", people},
			{"GET", "/admin/groups/testers/imports", people},
			{"POST", "/admin/groups/testers/imports", writers},
			{"POST", "/admin/groups/testers/imports/1/confirm", writers},
			{"GET", "/admin/groups/testers/members.txt", editors},
			{"GET", "/internal/groups/testers", services},
			{"GET", "/internal/groups/testers/members", services},
			{"GET", "/internal/users/user-1/groups", services},
			{"POST", "/internal/group-uses", services},
			{"PUT", "/internal/group-uses", services},
		} {
			for _, role := range []string{"viewer", "editor", "publisher", "group-reader", "stranger", ""} {
				api.Roles = role
				got := api.Send(route.method, route.path, "").Status
				var right bool
				switch {
				case role == "":
					right = got == http.StatusUnauthorized
				case slices.Contains(strings.Fields(route.allowed), role):
					right = got != http.StatusUnauthorized && got != http.StatusForbidden && got < 500
				default:
					right = got == http.StatusForbidden
				}
				if !right {
					t.Errorf("production %v, role %q: %s %s = %d", production, role, route.method, route.path, got)
				}
			}

			// Only services get in without a second factor.
			api.Roles = strings.Fields(route.allowed)[0]
			got := api.Send(route.method, route.path, "", "X-Test-Password-Only", "yes")
			refused := got.Status == http.StatusForbidden && strings.Contains(got.Body, `"code":"second_factor_required"`)
			if refused == (route.allowed == services) {
				t.Errorf("production %v, password alone: %s %s = %d %s", production, route.method, route.path, got.Status, got.Body)
			}
		}
	}
}

func TestUnknownAddress(t *testing.T) {
	t.Parallel()
	api := serveFake(t)
	if got := api.Send("GET", "/admin", "").Status; got != http.StatusNotFound {
		t.Errorf("unknown address = %d, want 404", got)
	}
	if got := api.Send("DELETE", "/admin/groups/testers", "").Status; got != http.StatusMethodNotAllowed {
		t.Errorf("unknown method = %d, want 405", got)
	}
}

func TestRequestsFromOtherSitesAreRefused(t *testing.T) {
	t.Parallel()
	api := serveFake(t)
	const group = `{"key":"x","name":"X"}`
	got := api.Send("POST", "/admin/groups", group, "Sec-Fetch-Site", "cross-site", "Origin", "https://evil.example")
	if got.Status != http.StatusForbidden {
		t.Errorf("request of another site = %d, want 403", got.Status)
	}
	if got := api.Send("POST", "/admin/groups", group); got.Status != http.StatusCreated {
		t.Errorf("request of a program = %d, want 201", got.Status)
	}
}
