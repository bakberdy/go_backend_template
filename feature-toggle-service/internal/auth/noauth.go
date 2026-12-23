package auth

import "net/http"

// NoAuth lets every request in with every role and a second factor. It is for
// development only: the configuration refuses it in production.
type NoAuth struct{}

func (NoAuth) Authenticate(*http.Request) (Caller, error) {
	return Caller{
		ID:           "local-developer",
		Name:         "Local developer",
		Client:       "local-developer",
		Roles:        []string{RoleViewer, RoleEditor, RolePublisher, RoleToggleReader},
		SecondFactor: true,
	}, nil
}

// DebugUser is NoAuth for the apps. The user is the one that the header
// X-Debug-User-Id names, or nobody.
type DebugUser struct{}

func (DebugUser) Authenticate(r *http.Request) (Caller, error) {
	return Caller{ID: r.Header.Get("X-Debug-User-Id")}, nil
}
