package auth

import "net/http"

// NoAuth lets every request in with every role. It is for development only:
// the configuration refuses it in production.
type NoAuth struct{}

func (NoAuth) Authenticate(*http.Request) (Caller, error) {
	return Caller{
		ID:     "local-developer",
		Name:   "Local developer",
		Client: "local-developer",
		Roles:  []string{RoleViewer, RoleEditor, RolePublisher, RoleGroupReader},
	}, nil
}
