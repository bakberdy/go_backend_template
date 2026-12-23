package auth_test

import (
	"testing"

	"account-service/internal/auth"
)

func TestHasAny(t *testing.T) {
	caller := auth.Caller{Roles: []string{"a", "b"}}
	if !caller.HasAny("c", "b") {
		t.Error("one matching role must be enough")
	}
	if caller.HasAny("c") || caller.HasAny() || (auth.Caller{}).HasAny("a") {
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
