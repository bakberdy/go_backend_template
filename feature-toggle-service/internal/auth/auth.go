// Package auth answers who makes a request and which roles they have.
package auth

import (
	"context"
	"errors"
	"net/http"
	"slices"
)

// Roles of this service.
const (
	RoleViewer       = "viewer"
	RoleEditor       = "editor"
	RolePublisher    = "publisher"
	RoleToggleReader = "toggle-reader"
)

var (
	// ErrUnauthenticated means the request has no valid sign-in.
	ErrUnauthenticated = errors.New("not signed in")
	// ErrUnavailable means the sign-in can't be checked right now.
	ErrUnavailable = errors.New("sign-in can't be checked")
)

// Caller is the person or service behind a request.
type Caller struct {
	ID string
	// Name is empty when the token has none, as that of a service.
	Name string
	// Username is what the caller signs in with. For an app user that is the
	// e-mail address, so it must never pass for a name there.
	Username string
	// Client is the application that got the token: the calling service, or the
	// app or admin panel that a person uses.
	Client string
	Roles  []string
	// SecondFactor means that a person signed in with more than a password: also
	// with a passkey or an authenticator app. A service never has one.
	SecondFactor bool
}

// HasAny reports whether the caller has at least one of roles.
func (c Caller) HasAny(roles ...string) bool {
	return slices.ContainsFunc(roles, func(role string) bool {
		return slices.Contains(c.Roles, role)
	})
}

// Authenticator finds the caller of a request. It returns ErrUnauthenticated
// when there is none and ErrUnavailable when it can't tell.
type Authenticator interface {
	Authenticate(r *http.Request) (Caller, error)
}

type contextKey struct{}

// WithCaller stores the caller in a request's context.
func WithCaller(ctx context.Context, c Caller) context.Context {
	return context.WithValue(ctx, contextKey{}, c)
}

// CallerFrom returns the caller stored by WithCaller.
func CallerFrom(ctx context.Context) Caller {
	c, _ := ctx.Value(contextKey{}).(Caller)
	return c
}
