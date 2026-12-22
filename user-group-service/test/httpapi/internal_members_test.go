package httpapi_test

import (
	"testing"

	"user-group-service/test/support"
)

func TestInternalMembers(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	api.CreateGroup("testers")
	api.WantBody("/internal/groups/testers/members", `{"next_cursor":"","user_ids":[]}`)
	api.Load("testers", "add", "a\nb/1\nc")

	api.WantBody("/internal/groups/testers/members?limit=2", `{"next_cursor":"b/1","user_ids":["a","b/1"]}`)
	api.WantBody("/internal/groups/testers/members?limit=2&cursor=b%2F1", `{"next_cursor":"","user_ids":["c"]}`)
	for _, limit := range []string{"0", "-1", "ten"} {
		api.WantError(400, "bad_request", "GET", "/internal/groups/testers/members?limit="+limit, "")
	}
	api.WantError(422, "validation_failed", "GET", "/internal/groups/testers/members?limit=10001", "")
	api.WantError(404, "group_not_found", "GET", "/internal/groups/unknown/members", "")
}

func TestInternalUserGroups(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	for _, key := range []string{"testers", "premium", "old"} {
		api.CreateGroup(key)
		api.Load(key, "add", "a/1")
	}
	api.Want(200, "POST", "/admin/groups/old/archive", "")
	api.WantBody("/internal/users/a%2F1/groups", `{"groups":["premium","testers"]}`)
	api.WantBody("/internal/users/stranger/groups", `{"groups":[]}`)
	api.WantError(400, "invalid_user_id", "GET", "/internal/users/a%20b/groups", "")
}
