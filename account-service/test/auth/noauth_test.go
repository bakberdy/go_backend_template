package auth_test

import (
	"net/http/httptest"
	"testing"

	"account-service/internal/auth"
)

func TestNoAuthLetsAnybodyBeAnyUser(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	for header, want := range map[string]string{"": "local-developer", "user-1": "user-1"} {
		r.Header.Set("X-Debug-User-Id", header)
		if caller, err := (auth.NoAuth{}).Authenticate(r); err != nil || caller.ID != want || caller.Name == "" || caller.Roles != nil || caller.SecondFactor {
			t.Errorf("header %q: caller = %+v, error %v, want the user %q", header, caller, err, want)
		}
	}
}
