package httpapi_test

import (
	"testing"

	"user-group-service/test/support"
)

func TestInternalGroup(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	api.CreateGroup("testers")
	api.Load("testers", "add", "a\nb")
	api.WantBody("/internal/groups/testers", `{"key":"testers","member_count":2,"name":"Group","revision":1}`)

	api.WantError(404, "group_not_found", "GET", "/internal/groups/unknown", "")
	api.Want(200, "POST", "/admin/groups/testers/archive", "")
	api.WantError(404, "group_not_found", "GET", "/internal/groups/testers", "")
}
