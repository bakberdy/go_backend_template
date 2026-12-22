package httpapi_test

import (
	"context"
	"errors"
	"testing"

	"feature-toggle-service/internal/httpapi"
)

func TestHealth(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		database error
		ready    int
	}{
		{nil, 204},
		{errors.New("database is down"), 503},
	} {
		api := serveFake(t, func(o *httpapi.Options) { o.Ready = func(context.Context) error { return tt.database } })
		api.Roles = "" // needs no sign-in
		if got := api.Send("GET", "/readyz", "").Status; got != tt.ready {
			t.Errorf("readyz with error %v = %d, want %d", tt.database, got, tt.ready)
		}
		if got := api.Send("GET", "/healthz", "").Status; got != 204 {
			t.Errorf("healthz with error %v = %d, want 204", tt.database, got)
		}
	}
}
