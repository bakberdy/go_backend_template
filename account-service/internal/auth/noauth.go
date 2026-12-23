package auth

import (
	"cmp"
	"net/http"
)

// NoAuth lets every request in. The user is the one that the header
// X-Debug-User-Id names, or local-developer. It is for development only: the
// configuration refuses it in production.
type NoAuth struct{}

func (NoAuth) Authenticate(r *http.Request) (Caller, error) {
	return Caller{ID: cmp.Or(r.Header.Get("X-Debug-User-Id"), "local-developer"), Name: "Local developer"}, nil
}
