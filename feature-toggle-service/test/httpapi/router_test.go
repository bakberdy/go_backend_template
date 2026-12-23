package httpapi_test

import (
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"

	"feature-toggle-service/internal/httpapi"
	"feature-toggle-service/internal/toggle"
	"feature-toggle-service/test/support"
)

// serveFake starts the API without a database. It has the category seasonal and
// the toggle badge.
func serveFake(t *testing.T, change ...func(*httpapi.Options)) *support.API {
	t.Helper()
	service := toggle.NewService(support.NewFakeStore(), &support.FakeGroups{}, slog.New(slog.DiscardHandler))
	badge := support.ParseJSON[toggle.Draft](t, `{"name":"badge","category":"seasonal","type":"bool","default":false,"rules":[],"owner":"mobile"}`)
	if _, err := service.Create(t.Context(), badge, toggle.Actor{}); err != nil {
		t.Fatal(err)
	}
	options := httpapi.Options{Toggles: service}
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
		services = "toggle-reader"
	)
	for _, production := range []bool{false, true} {
		writers := editors
		if production {
			writers = "publisher"
		}
		api := serveFake(t, func(o *httpapi.Options) { o.Production = production })
		for _, route := range []struct{ method, path, allowed string }{
			{"GET", "/admin/feature-toggles", people},
			{"POST", "/admin/feature-toggles", writers},
			{"GET", "/admin/feature-toggles/badge", people},
			{"PUT", "/admin/feature-toggles/badge", writers},
			{"POST", "/admin/feature-toggles/badge/archive", writers},
			{"POST", "/admin/feature-toggles/badge/preview", people},
			{"GET", "/admin/feature-toggles/badge/history", people},
			{"POST", "/admin/feature-toggles/badge/restore", writers},
			{"GET", "/admin/categories", people},
			{"POST", "/admin/categories", writers},
			{"PUT", "/admin/categories/seasonal", writers},
			{"DELETE", "/admin/categories/seasonal", writers},
			{"GET", "/internal/feature-toggles/badge?platform=ios&app_version=1", services},
		} {
			for _, role := range []string{"viewer", "editor", "publisher", "toggle-reader", "stranger", ""} {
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
		api.Roles = ""
		if got := api.AppValues("", "ios", "1"); got.Status != http.StatusOK {
			t.Errorf("the apps need a role: %d", got.Status)
		}
	}
}

func TestUnknownAddress(t *testing.T) {
	t.Parallel()
	api := serveFake(t)
	if got := api.Send("GET", "/admin", "").Status; got != http.StatusNotFound {
		t.Errorf("unknown address = %d, want 404", got)
	}
	// A toggle is archived, never deleted.
	if got := api.Send("DELETE", "/admin/feature-toggles/badge", "").Status; got != http.StatusMethodNotAllowed {
		t.Errorf("unknown method = %d, want 405", got)
	}
}

func TestRequestsFromOtherSitesAreRefused(t *testing.T) {
	t.Parallel()
	api := serveFake(t)
	const category = `{"key":"x","name":"X"}`
	got := api.Send("POST", "/admin/categories", category, "Sec-Fetch-Site", "cross-site", "Origin", "https://evil.example")
	if got.Status != http.StatusForbidden {
		t.Errorf("request of another site = %d, want 403", got.Status)
	}
	if got := api.Send("POST", "/admin/categories", category); got.Status != http.StatusCreated {
		t.Errorf("request of a program = %d, want 201", got.Status)
	}
}
