package httpapi_test

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"account-service/internal/account"
	"account-service/internal/auth"
	"account-service/internal/httpapi"
	"account-service/test/support"
)

func TestInternalErrorHidesDetails(t *testing.T) {
	store := &support.FakeStore{Err: errors.New("table accounts is broken")}
	w, log := logged(httptest.NewRequest("GET", "/profile", nil), httpapi.Options{
		Accounts: account.NewService(store), Authenticator: auth.NoAuth{},
	})
	if w.Code != 500 || !strings.Contains(w.Body.String(), `"code":"internal"`) || strings.Contains(w.Body.String(), "table") {
		t.Errorf("answer = %d %s", w.Code, w.Body)
	}
	if !strings.Contains(log, "table accounts is broken") {
		t.Errorf("the log has no reason: %s", log)
	}
}

func TestErrorCodes(t *testing.T) {
	t.Parallel()
	api := serveFake(t)
	api.WantError(422, "invalid_display_name", "PUT", "/profile", `{"display_name":"A"}`)
	api.WantError(422, "invalid_display_name", "PUT", "/profile", `{}`)
	api.WantError(422, "display_name_not_allowed", "PUT", "/profile", `{"display_name":"An\nna"}`)
	api.WantBody("GET", "/profile", "", `{"display_name":"Anna"}`)
}
