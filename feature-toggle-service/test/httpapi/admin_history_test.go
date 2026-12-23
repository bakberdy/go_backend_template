package httpapi_test

import (
	"net/http"
	"testing"

	"feature-toggle-service/internal/auth"
	"feature-toggle-service/internal/httpapi"
	"feature-toggle-service/test/support"
)

func TestHistoryAndRestore(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	const path = "/admin/feature-toggles/badge"
	api.CreateToggle("badge", `[{"when":{"groups":["testers"]},"value":true}]`)
	if got := api.Send("PUT", path, support.ToggleBody("badge", `[]`, 1), "X-Test-Name", "Ünal"); got.Status != 200 {
		t.Fatalf("update = %d %s", got.Status, got.Body)
	}

	history := func(query string) []any { return api.Want(200, "GET", path+"/history"+query, "")["changes"].([]any) }
	changes := history("")
	if len(changes) != 2 {
		t.Fatalf("history = %v", changes)
	}
	last, first := changes[0].(map[string]any), changes[1].(map[string]any)
	if last["revision"] != 2.0 || support.JSON(t, last["before"]) != support.JSON(t, first["after"]) || last["changed_at"] == "" ||
		support.JSON(t, last["changed_by"]) != `{"id":"id of Ünal","name":"Ünal"}` {
		t.Errorf("last change = %v", last)
	}
	if before, found := first["before"]; before != nil || !found {
		t.Errorf("first change = %v", first)
	}

	restored := api.Want(200, "POST", path+"/restore", `{"revision":1,"based_on_revision":2}`)
	if restored["revision"] != 3.0 || len(restored["rules"].([]any)) != 1 {
		t.Errorf("restored = %v", restored)
	}
	if all, older := history(""), history("?before=3"); len(all) != 3 || len(older) != 2 || support.JSON(t, older) != support.JSON(t, changes) {
		t.Errorf("history after restoring = %v", all)
	}

	// Restoring also brings an archived toggle back.
	api.Want(200, "POST", path+"/archive", "")
	if restored := api.Want(200, "POST", path+"/restore", `{"revision":3,"based_on_revision":4}`); restored["archived"] != false {
		t.Errorf("restored = %v", restored)
	}

	api.WantError(409, "toggle_changed", "POST", path+"/restore", `{"revision":1,"based_on_revision":4}`)
	api.WantError(422, "validation_failed", "POST", path+"/restore", `{"revision":5,"based_on_revision":5}`)
	api.WantError(422, "validation_failed", "POST", path+"/restore", `{"revision":1}`)
	api.WantError(404, "toggle_not_found", "POST", "/admin/feature-toggles/unknown/restore", `{"revision":1,"based_on_revision":1}`)
	api.WantError(404, "toggle_not_found", "GET", "/admin/feature-toggles/unknown/history", "")
	for _, before := range []string{"0", "-1", "x"} {
		api.WantError(400, "bad_request", "GET", path+"/history?before="+before, "")
	}
}

// nameless signs in somebody who has no name in Keycloak.
type nameless struct{}

func (nameless) Authenticate(*http.Request) (auth.Caller, error) {
	return auth.Caller{ID: "u-2", Username: "vera", Roles: []string{auth.RoleEditor}, SecondFactor: true}, nil
}

func TestHistoryNamesSomebodyWithoutAName(t *testing.T) {
	t.Parallel()
	api := serveFake(t, func(o *httpapi.Options) { o.Authenticator = nameless{} })
	api.Want(200, "POST", "/admin/feature-toggles/badge/archive", "")
	last := api.Want(200, "GET", "/admin/feature-toggles/badge/history", "")["changes"].([]any)[0].(map[string]any)
	if by := support.JSON(t, last["changed_by"]); by != `{"id":"u-2","name":"vera"}` {
		t.Errorf("changed by %s, want the user name", by)
	}
}
