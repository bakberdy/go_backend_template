package httpapi_test

import (
	"fmt"
	"strings"
	"testing"

	"user-group-service/test/support"
)

func TestGroupInUseCantBeArchived(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	api.CreateGroup("testers")
	api.CreateGroup("premium")
	const archive = "/admin/groups/testers/archive"

	if got := api.Send("POST", "/internal/group-uses", `{"item":"badge","groups":["testers","premium"]}`); got.Status != 204 || got.Body != "" {
		t.Fatalf("add uses = %d %q, want 204 without a body", got.Status, got.Body)
	}
	if got := api.Send("PUT", "/internal/group-uses", `{"uses":{"welcome":["testers"]}}`, "X-Test-Client", "push-service"); got.Status != 200 {
		t.Fatalf("replace uses = %d %s", got.Status, got.Body)
	}
	want := `{"code":"group_in_use","message":"This group is still in use, so it can't be archived.",` +
		`"used_by":[{"service":"push-service","item":"welcome"},{"service":"test-service","item":"badge"}]}`
	if got := api.Send("POST", archive, ""); got.Status != 409 || got.Body != want {
		t.Errorf("archive = %d %s, want 409 %s", got.Status, got.Body, want)
	}

	// A complete list replaces only the uses of the service that sends it.
	if answer := api.Want(200, "PUT", "/internal/group-uses", `{"uses":{"badge":["premium"]}}`); len(answer["unknown_groups"].([]any)) != 0 {
		t.Errorf("unknown groups = %v", answer)
	}
	if used := api.WantError(409, "group_in_use", "POST", archive, "")["used_by"].([]any); len(used) != 1 {
		t.Errorf("used by %v, want only the push-service", used)
	}
	if got := api.Send("PUT", "/internal/group-uses", `{"uses":{}}`, "X-Test-Client", "push-service"); got.Status != 200 {
		t.Fatalf("replace uses = %d %s", got.Status, got.Body)
	}
	api.Want(200, "POST", archive, "")
}

func TestUseOfUnknownGroups(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	api.CreateGroup("testers")
	api.CreateGroup("old")
	api.Want(200, "POST", "/admin/groups/old/archive", "")

	want := `{"code":"unknown_groups","message":"Some groups don't exist or are archived.","unknown_groups":["old","unknown"]}`
	got := api.Send("POST", "/internal/group-uses", `{"item":"badge","groups":["unknown","testers","old"]}`)
	if got.Status != 422 || got.Body != want {
		t.Errorf("add uses = %d %s, want 422 %s", got.Status, got.Body, want)
	}
	// The complete list keeps what is right, so one wrong group doesn't leave
	// all others without protection.
	got = api.Send("PUT", "/internal/group-uses", `{"uses":{"badge":["unknown","testers","old"]}}`)
	if got.Status != 200 || got.Body != `{"unknown_groups":["old","unknown"]}` {
		t.Errorf("replace uses = %d %s", got.Status, got.Body)
	}
	api.WantError(409, "group_in_use", "POST", "/admin/groups/testers/archive", "")
}

func TestUsesRefuseWrongRequests(t *testing.T) {
	t.Parallel()
	api := serveFake(t)
	for _, tt := range []struct {
		method, body string
		status       int
		code         string
	}{
		{"POST", `{"item":"badge"}`, 422, "validation_failed"},
		{"POST", `{"item":"","groups":["testers"]}`, 422, "validation_failed"},
		// The service is taken from the token, never from the request.
		{"POST", `{"service":"other","item":"badge","groups":["testers"]}`, 400, "bad_request"},
		{"PUT", `{}`, 422, "validation_failed"},
		{"PUT", `{"uses":{"badge":["Testers"]}}`, 422, "validation_failed"},
		{"PUT", `{"uses":{"badge":"testers"}}`, 400, "bad_request"},
	} {
		api.WantError(tt.status, tt.code, tt.method, "/internal/group-uses", tt.body)
	}
}

func TestLongListOfUses(t *testing.T) {
	t.Parallel()
	api := serveFake(t)
	list := func(items int) string {
		uses := make([]string, items)
		for i := range uses {
			uses[i] = fmt.Sprintf(`"item-%06d":["testers"]`, i)
		}
		return `{"uses":{` + strings.Join(uses, ",") + `}}`
	}
	api.Want(200, "PUT", "/internal/group-uses", list(50_000))
	api.WantError(413, "too_large", "PUT", "/internal/group-uses", list(250_000))

	// One item can have many groups too.
	groups := make([]string, 1000)
	for i := range groups {
		groups[i] = fmt.Sprintf("%q", fmt.Sprintf("%s_%04d", strings.Repeat("g", 59), i))
	}
	if got := api.Send("POST", "/internal/group-uses", `{"item":"badge","groups":[`+strings.Join(groups, ",")+`]}`); got.Status != 204 {
		t.Errorf("1000 groups of one item = %d %s, want 204", got.Status, got.Body)
	}
}
