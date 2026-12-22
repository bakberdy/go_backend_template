package httpapi_test

import (
	"testing"

	"user-group-service/test/support"
)

func TestCreateGroup(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	api.WantBody("/admin/groups", `{"groups":[]}`)

	g := api.Want(201, "POST", "/admin/groups", `{"key":"testers","name":"Testers","description":"QA"}`)
	if g["key"] != "testers" || g["name"] != "Testers" || g["description"] != "QA" || g["archived"] != false ||
		g["member_count"] != 0.0 || g["revision"] != 0.0 || g["created_at"] == "" {
		t.Errorf("group = %v", g)
	}
	api.WantError(409, "key_taken", "POST", "/admin/groups", `{"key":"testers","name":"Again"}`)
}

func TestUpdateGroup(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	api.CreateGroup("testers")
	api.Want(200, "PUT", "/admin/groups/testers", `{"name":"QA team"}`)
	if g := api.Want(200, "GET", "/admin/groups/testers", ""); g["name"] != "QA team" {
		t.Errorf("group = %v", g)
	}
	// Other services store the key, so it never changes.
	api.WantError(400, "bad_request", "PUT", "/admin/groups/testers", `{"key":"new","name":"QA team"}`)
}

func TestArchiveGroup(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	api.CreateGroup("testers")
	if g := api.Want(200, "POST", "/admin/groups/testers/archive", ""); g["archived"] != true {
		t.Errorf("group = %v", g)
	}
	api.WantError(409, "group_archived", "PUT", "/admin/groups/testers", `{"name":"X"}`)
	api.WantError(409, "group_archived", "POST", "/admin/groups/testers/archive", "")
}

func TestFindGroups(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	for _, key := range []string{"testers", "beta_testers", "old"} {
		api.CreateGroup(key)
	}
	api.Want(200, "POST", "/admin/groups/old/archive", "")
	for query, want := range map[string]int{"": 2, "?search=beta": 1, "?archived=true": 1, "?archived=false&search=old": 0} {
		if groups := api.Want(200, "GET", "/admin/groups"+query, "")["groups"].([]any); len(groups) != want {
			t.Errorf("%q finds %d groups, want %d", query, len(groups), want)
		}
	}
	api.WantError(400, "bad_request", "GET", "/admin/groups?archived=maybe", "")
}
