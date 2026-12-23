package httpapi_test

import (
	"net/http"
	"slices"
	"testing"

	"user-group-service/internal/auth"
	"user-group-service/internal/httpapi"
	"user-group-service/test/support"
)

func TestHistory(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	api.CreateGroup("testers")
	api.Load("testers", "add", "a")
	api.Send("GET", "/admin/groups/testers/members.txt", "")

	var actions []string
	for _, e := range api.Want(200, "GET", "/admin/groups/testers/history", "")["events"].([]any) {
		event := e.(map[string]any)
		actions = append(actions, event["action"].(string))
		if actor := event["actor"].(map[string]any); actor["id"] != "u-1" || actor["name"] != "Test Person" || event["created_at"] == nil {
			t.Errorf("event = %v", event)
		}
	}
	if want := []string{"members_downloaded", "members_changed", "created"}; !slices.Equal(actions, want) {
		t.Errorf("history = %v, want %v", actions, want)
	}
}

// nameless signs in somebody who has no name in Keycloak.
type nameless struct{}

func (nameless) Authenticate(*http.Request) (auth.Caller, error) {
	return auth.Caller{ID: "u-2", Username: "vera", Roles: []string{auth.RoleEditor}, SecondFactor: true}, nil
}

func TestHistoryNamesSomebodyWithoutAName(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t, func(o *httpapi.Options) { o.Authenticator = nameless{} })
	api.CreateGroup("testers")
	event := api.Want(200, "GET", "/admin/groups/testers/history", "")["events"].([]any)[0].(map[string]any)
	if actor := event["actor"].(map[string]any); actor["id"] != "u-2" || actor["name"] != "vera" {
		t.Errorf("actor = %v, want the user name", actor)
	}
}
