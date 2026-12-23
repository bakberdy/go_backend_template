package auth_test

import (
	"net/http/httptest"
	"testing"

	"feature-toggle-service/internal/auth"
)

func TestNoAuthGivesEverything(t *testing.T) {
	caller, err := auth.NoAuth{}.Authenticate(httptest.NewRequest("GET", "/", nil))
	if err != nil || caller.ID == "" || caller.Name == "" || caller.Client == "" || !caller.SecondFactor {
		t.Fatalf("caller = %+v, error %v", caller, err)
	}
	for _, role := range []string{auth.RoleViewer, auth.RoleEditor, auth.RolePublisher, auth.RoleToggleReader} {
		if !caller.HasAny(role) {
			t.Errorf("no role %s", role)
		}
	}
}

func TestDebugUser(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	for _, want := range []string{"", "user-1"} {
		r.Header.Set("X-Debug-User-Id", want)
		if caller, err := (auth.DebugUser{}).Authenticate(r); err != nil || caller.ID != want || caller.Roles != nil {
			t.Errorf("caller = %+v, error %v, want the user %q", caller, err, want)
		}
	}
}
