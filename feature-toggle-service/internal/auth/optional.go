package auth

import "net/http"

// Optional also lets requests without a token in, as nobody. A wrong token is
// refused as usual: a user whose sign-in has expired must not silently get what
// is meant for nobody.
type Optional struct{ Authenticator }

func (o Optional) Authenticate(r *http.Request) (Caller, error) {
	if _, found := r.Header["Authorization"]; !found {
		return Caller{}, nil
	}
	return o.Authenticator.Authenticate(r)
}
