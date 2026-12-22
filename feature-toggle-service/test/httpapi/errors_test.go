package httpapi_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"feature-toggle-service/internal/auth"
	"feature-toggle-service/internal/httpapi"
	"feature-toggle-service/internal/toggle"
	"feature-toggle-service/test/support"
)

func TestInternalErrorHidesDetails(t *testing.T) {
	store := support.NewFakeStore()
	store.Fail(errors.New("table toggles is broken"))
	w, log := logged(httptest.NewRequest("GET", "/admin/feature-toggles", nil), httpapi.Options{
		Toggles: newService(store, &support.FakeGroups{}), Authenticator: auth.NoAuth{},
	})
	if w.Code != 500 || !strings.Contains(w.Body.String(), `"code":"internal"`) || strings.Contains(w.Body.String(), "table") {
		t.Errorf("answer = %d %s", w.Code, w.Body)
	}
	if !strings.Contains(log, "table toggles is broken") {
		t.Errorf("the log has no reason: %s", log)
	}
}

// Before the toggles are loaded there is nothing to answer.
func TestNotLoadedYet(t *testing.T) {
	r := httptest.NewRequest("GET", "/feature-toggles", nil)
	w, log := logged(r, httpapi.Options{Toggles: newService(support.NewFakeStore(), &support.FakeGroups{}), AppAuthenticator: auth.DebugUser{}})
	if w.Code != 503 || !strings.Contains(w.Body.String(), `"code":"not_ready"`) || !strings.Contains(log, "aren't loaded yet") {
		t.Errorf("answer = %d %s, log %s", w.Code, w.Body, log)
	}
}

// The person learns that the groups can't be checked, and the log says why.
func TestGroupsUnavailable(t *testing.T) {
	groups := &support.FakeGroups{Before: func(context.Context, string) error {
		return errors.Join(toggle.ErrGroupsUnavailable, errors.New("connection refused"))
	}}
	body := support.ToggleBody("badge", `[{"when":{"groups":["testers"]},"value":true}]`, 0)
	r := httptest.NewRequest("POST", "/admin/feature-toggles", strings.NewReader(body))
	w, log := logged(r, httpapi.Options{Toggles: newService(support.NewFakeStore(), groups), Authenticator: auth.NoAuth{}})
	if w.Code != 503 || !strings.Contains(w.Body.String(), `"code":"groups_unavailable"`) || strings.Contains(w.Body.String(), "refused") {
		t.Errorf("answer = %d %s", w.Code, w.Body)
	}
	if !strings.Contains(log, "connection refused") {
		t.Errorf("the log has no reason: %s", log)
	}
}
