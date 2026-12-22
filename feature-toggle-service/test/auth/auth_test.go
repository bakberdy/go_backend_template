package auth_test

import (
	"testing"

	"feature-toggle-service/internal/auth"
)

func TestHasAny(t *testing.T) {
	caller := auth.Caller{Roles: []string{auth.RoleViewer, auth.RoleEditor}}
	if !caller.HasAny(auth.RolePublisher, auth.RoleEditor) {
		t.Error("one matching role must be enough")
	}
	if caller.HasAny(auth.RolePublisher) || caller.HasAny() || (auth.Caller{}).HasAny(auth.RoleViewer) {
		t.Error("a caller without a matching role must not pass")
	}
}

func TestCallerFrom(t *testing.T) {
	if caller := auth.CallerFrom(t.Context()); caller.ID != "" || caller.Roles != nil {
		t.Errorf("caller of an empty context = %+v", caller)
	}
	ctx := auth.WithCaller(t.Context(), auth.Caller{ID: "u-1"})
	if caller := auth.CallerFrom(ctx); caller.ID != "u-1" {
		t.Errorf("caller = %+v", caller)
	}
}
