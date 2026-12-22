package auth_test

import (
	"errors"
	"net/http"
	"testing"

	"feature-toggle-service/internal/auth"
)

// onlyRight knows one token.
type onlyRight struct{}

func (onlyRight) Authenticate(r *http.Request) (auth.Caller, error) {
	if r.Header.Get("Authorization") != "Bearer right" {
		return auth.Caller{}, auth.ErrUnauthenticated
	}
	return auth.Caller{ID: "user-1"}, nil
}

func TestOptional(t *testing.T) {
	optional := auth.Optional{Authenticator: onlyRight{}}
	for _, tt := range []struct{ authorization, wantID string }{{"", ""}, {"Bearer right", "user-1"}} {
		if caller, err := optional.Authenticate(request(tt.authorization)); err != nil || caller.ID != tt.wantID {
			t.Errorf("%q: caller = %+v, error %v, want %q", tt.authorization, caller, err, tt.wantID)
		}
	}
	// Whoever tries to sign in must not get the values of nobody.
	empty := request("")
	empty.Header["Authorization"] = []string{""}
	for _, r := range []*http.Request{request("Bearer wrong"), request("Basic abc"), empty} {
		if caller, err := optional.Authenticate(r); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Errorf("%q: caller = %+v, error %v, want ErrUnauthenticated", r.Header["Authorization"], caller, err)
		}
	}
}
