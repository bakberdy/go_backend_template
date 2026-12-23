package auth_test

import (
	"net/http/httptest"
	"testing"

	"user-group-service/internal/auth"
)

func TestNoAuthGivesEverything(t *testing.T) {
	caller, err := auth.NoAuth{}.Authenticate(httptest.NewRequest("GET", "/", nil))
	if err != nil || caller.ID == "" || caller.Name == "" || caller.Client == "" || !caller.SecondFactor {
		t.Fatalf("caller = %+v, error %v", caller, err)
	}
	for _, role := range []string{auth.RoleViewer, auth.RoleEditor, auth.RolePublisher, auth.RoleGroupReader} {
		if !caller.HasAny(role) {
			t.Errorf("no role %s", role)
		}
	}
}
