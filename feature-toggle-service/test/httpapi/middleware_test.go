package httpapi_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"feature-toggle-service/internal/auth"
	"feature-toggle-service/internal/httpapi"
	"feature-toggle-service/internal/toggle"
	"feature-toggle-service/test/support"
)

func newService(store toggle.Store, groups toggle.GroupService) *toggle.Service {
	return toggle.NewService(store, groups, slog.New(slog.DiscardHandler))
}

// logged sends one request without a network and returns the answer and the log.
func logged(r *http.Request, options httpapi.Options) (*httptest.ResponseRecorder, string) {
	var log bytes.Buffer
	options.Logger = slog.New(slog.NewJSONHandler(&log, nil))
	w := httptest.NewRecorder()
	httpapi.New(options).ServeHTTP(w, r)
	return w, log.String()
}

func TestRequestID(t *testing.T) {
	for id, kept := range map[string]bool{
		"abc-1.2_3": true, "": false, "with space": false, `a"b`: false, strings.Repeat("a", 65): false,
	} {
		r := httptest.NewRequest("GET", "/healthz", nil)
		r.Header.Set("X-Request-ID", id)
		w, log := logged(r, httpapi.Options{})
		got := w.Header().Get("X-Request-ID")
		if got == "" || (got == id) != kept || !strings.Contains(log, `"request_id":"`+got+`"`) {
			t.Errorf("request ID %q became %q, log %s", id, got, log)
		}
	}
}

func TestLogHasNoUserIDs(t *testing.T) {
	r := httptest.NewRequest("GET", "/internal/feature-toggles/badge?user_id=secret-user&platform=ios&app_version=1", nil)
	_, log := logged(r, httpapi.Options{Toggles: newService(support.NewFakeStore(), &support.FakeGroups{}), Authenticator: auth.NoAuth{}})
	if !strings.Contains(log, `"route":"GET /internal/feature-toggles/{name}"`) || strings.Contains(log, "secret-user") {
		t.Errorf("log = %s", log)
	}
}

func TestPanicBecomesAnError(t *testing.T) {
	w, log := logged(httptest.NewRequest("GET", "/readyz", nil), httpapi.Options{
		Ready: func(context.Context) error { panic("boom") },
	})
	if w.Code != http.StatusInternalServerError || !strings.Contains(w.Body.String(), `"code":"internal"`) || strings.Contains(w.Body.String(), "boom") {
		t.Errorf("answer = %d %s", w.Code, w.Body)
	}
	if !strings.Contains(log, "boom") || !strings.Contains(log, `"status":500`) {
		t.Errorf("log = %s", log)
	}
}

// failingAuth can't sign anyone in, for the same reason every time.
type failingAuth struct{ err error }

var errUnauthenticated = auth.ErrUnauthenticated

func (a failingAuth) Authenticate(*http.Request) (auth.Caller, error) { return auth.Caller{}, a.err }

func TestSignInErrors(t *testing.T) {
	for _, tt := range []struct {
		err    error
		status int
		code   string
	}{
		{auth.ErrUnauthenticated, http.StatusUnauthorized, "unauthenticated"},
		{auth.ErrUnavailable, http.StatusServiceUnavailable, "sign_in_unavailable"},
		{errors.New("anything else"), http.StatusServiceUnavailable, "sign_in_unavailable"},
	} {
		w, log := logged(httptest.NewRequest("GET", "/admin/feature-toggles", nil), httpapi.Options{Authenticator: failingAuth{tt.err}})
		if w.Code != tt.status || !strings.Contains(w.Body.String(), `"code":"`+tt.code+`"`) || !strings.Contains(log, tt.err.Error()) {
			t.Errorf("%v: answer %d %s, log %s", tt.err, w.Code, w.Body, log)
		}
		if asks := w.Header().Get("WWW-Authenticate") == `Bearer, DPoP algs="ES256"`; asks != (tt.status == http.StatusUnauthorized) {
			t.Errorf("%v: WWW-Authenticate = %q", tt.err, w.Header().Get("WWW-Authenticate"))
		}
	}
}
