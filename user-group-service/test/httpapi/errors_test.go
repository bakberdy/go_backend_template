package httpapi_test

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"user-group-service/internal/auth"
	"user-group-service/internal/group"
	"user-group-service/internal/httpapi"
	"user-group-service/test/support"
)

func TestInternalErrorHidesDetails(t *testing.T) {
	store := &support.FakeStore{Err: errors.New("table groups is broken")}
	w, log := logged(httptest.NewRequest("GET", "/admin/groups", nil), httpapi.Options{
		Groups: group.NewService(store), Authenticator: auth.NoAuth{},
	})
	if w.Code != 500 || !strings.Contains(w.Body.String(), `"code":"internal"`) || strings.Contains(w.Body.String(), "table") {
		t.Errorf("answer = %d %s", w.Code, w.Body)
	}
	if !strings.Contains(log, "table groups is broken") {
		t.Errorf("the log has no reason: %s", log)
	}
}

func TestErrorCodes(t *testing.T) {
	t.Parallel()
	api := serveFake(t)
	api.WantError(404, "group_not_found", "GET", "/admin/groups/unknown", "")
	answer := api.WantError(422, "validation_failed", "POST", "/admin/groups", `{"key":"Bad Key","name":" "}`)
	if fields := answer["fields"].(map[string]any); len(fields) != 2 || fields["key"] == nil || fields["name"] == nil {
		t.Errorf("fields = %v", fields)
	}
	answer = api.Upload(422, "testers", "add", "ok\na b\n")
	line := answer["lines"].([]any)[0].(map[string]any)
	if answer["code"] != "invalid_file" || answer["invalid_lines"] != 1.0 || line["line"] != 2.0 || !strings.Contains(line["reason"].(string), "space") {
		t.Errorf("answer = %v", answer)
	}
}
