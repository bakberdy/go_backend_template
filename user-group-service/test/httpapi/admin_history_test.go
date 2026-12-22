package httpapi_test

import (
	"slices"
	"testing"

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
