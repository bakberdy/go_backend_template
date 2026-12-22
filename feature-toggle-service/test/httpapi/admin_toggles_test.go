package httpapi_test

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"feature-toggle-service/test/support"
)

func TestCreateToggle(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	api.WantBody("/admin/feature-toggles", `{"toggles":[]}`)

	created := api.Want(201, "POST", "/admin/feature-toggles", support.SeasonalAnimation)
	want := support.ParseJSON[map[string]any](t, support.SeasonalAnimation)
	want["description"], want["archived"], want["revision"], want["warnings"] = "", false, 1, map[string]any{}
	if got := support.JSON(t, created); got != support.JSON(t, want) {
		t.Errorf("created = %s\nwant %s", got, support.JSON(t, want))
	}
	if got := api.Want(200, "GET", "/admin/feature-toggles/seasonal_animation", ""); support.JSON(t, got) != support.JSON(t, want) {
		t.Errorf("read = %v", got)
	}
	api.WantError(409, "name_taken", "POST", "/admin/feature-toggles", support.SeasonalAnimation)
	api.WantError(404, "toggle_not_found", "GET", "/admin/feature-toggles/unknown", "")
}

// A wrong value is refused and nothing changes.
func TestWrongValueIsRefused(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	api.CreateToggle("badge", `[]`)
	const path = "/admin/feature-toggles/badge"
	before := api.Send("GET", path, "").Body
	body := strings.Replace(support.ToggleBody("badge", `[{"when":{},"value":"yes"}]`, 1), `"default":false`, `"default":10.5`, 1)
	got := api.Send("PUT", path, body)
	if want := `{"code":"validation_failed","message":"The toggle can't be saved.","fields":{` +
		`"default":"Must be true or false.","rules[0].value":"Must be true or false."}}`; got.Status != 422 || got.Body != want {
		t.Errorf("answer = %d %s, want 422 %s", got.Status, got.Body, want)
	}
	api.WantBody(path, before)
	if changes := api.Want(200, "GET", path+"/history", "")["changes"].([]any); len(changes) != 1 {
		t.Errorf("%d changes, want 1", len(changes))
	}
}

func TestUpdateToggle(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	api.CreateToggle("badge", `[]`)
	const path = "/admin/feature-toggles/badge"

	// Name and type may be left out.
	updated := api.Want(200, "PUT", path, `{"category":"seasonal","description":"New","default":true,"rules":[],"owner":"web","based_on_revision":1}`)
	if updated["description"] != "New" || updated["default"] != true || updated["owner"] != "web" || updated["revision"] != 2.0 || updated["type"] != "bool" {
		t.Errorf("updated = %v", updated)
	}
	if fields := api.WantError(422, "validation_failed", "PUT", path, `{"name":"new","type":"int","default":1,"category":"seasonal","rules":[],"owner":"web","based_on_revision":2}`)["fields"].(map[string]any); len(fields) != 2 || fields["name"] == nil || fields["type"] == nil {
		t.Errorf("fields = %v, want name and type", fields)
	}
	api.WantError(422, "validation_failed", "PUT", path, support.ToggleBody("badge", `[]`, 0))
	api.WantError(404, "toggle_not_found", "PUT", "/admin/feature-toggles/unknown", support.ToggleBody("unknown", `[]`, 1))
}

// Two people have loaded the same state. Only one of them can save.
func TestSecondEditorIsRefused(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	api.CreateToggle("badge", `[]`)
	const path = "/admin/feature-toggles/badge"
	statuses := make([]int, 2)
	var wait sync.WaitGroup
	for i := range statuses {
		wait.Go(func() {
			statuses[i] = api.Send("PUT", path, support.ToggleBody("badge", `[{"when":{},"value":true}]`, 1)).Status
		})
	}
	wait.Wait()
	if statuses[0]+statuses[1] != 200+409 {
		t.Errorf("answers = %v, want 200 and 409", statuses)
	}
	api.WantError(409, "toggle_changed", "PUT", path, support.ToggleBody("badge", `[]`, 1))
	api.Want(200, "PUT", path, support.ToggleBody("badge", `[]`, 2))
}

func TestArchiveToggle(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	api.CreateToggle("badge", `[]`)
	api.CreateToggle("profile", `[]`)
	if archived := api.Want(200, "POST", "/admin/feature-toggles/badge/archive", ""); archived["archived"] != true || archived["revision"] != 3.0 {
		t.Errorf("archived = %v", archived)
	}
	api.WantError(409, "toggle_archived", "POST", "/admin/feature-toggles/badge/archive", "")
	api.WantError(409, "toggle_archived", "PUT", "/admin/feature-toggles/badge", support.ToggleBody("badge", `[]`, 3))
	api.WantError(409, "name_taken", "POST", "/admin/feature-toggles", support.ToggleBody("badge", `[]`, 0))

	// The apps and other services don't see it any more, people do.
	if got := api.AppValues("", "ios", "1"); got.Body != `{"revision":3,"toggles":{"profile":{"type":"bool","value":false}}}` {
		t.Errorf("app values = %s", got.Body)
	}
	api.WantError(404, "toggle_not_found", "GET", "/internal/feature-toggles/badge?platform=ios&app_version=1", "")
	api.Want(200, "GET", "/admin/feature-toggles/badge", "")
	for query, want := range map[string]string{"": "profile", "?archived=true": "badge"} {
		toggles := api.Want(200, "GET", "/admin/feature-toggles"+query, "")["toggles"].([]any)
		if len(toggles) != 1 || toggles[0].(map[string]any)["name"] != want {
			t.Errorf("%q lists %v, want %s", query, toggles, want)
		}
	}
}

func TestFindToggles(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	api.Want(201, "POST", "/admin/categories", `{"key":"payments","name":"Payments"}`)
	api.CreateToggle("seasonal_badge", `[]`)
	api.CreateToggle("profile", `[]`)
	api.Want(201, "POST", "/admin/feature-toggles", strings.Replace(support.ToggleBody("badge_price", `[]`, 0), "seasonal", "payments", 1))
	for query, want := range map[string]int{
		"": 3, "?search=badge": 2, "?category=payments": 1, "?category=seasonal&search=badge": 1, "?category=unknown": 0, "?search=%00": 0,
		"?archived=false": 3, "?archived=true": 0,
	} {
		if toggles := api.Want(200, "GET", "/admin/feature-toggles"+query, "")["toggles"].([]any); len(toggles) != want {
			t.Errorf("%q finds %d toggles, want %d", query, len(toggles), want)
		}
	}
	api.WantError(400, "bad_request", "GET", "/admin/feature-toggles?archived=maybe", "")
}

func TestMisspelledConditionIsRefused(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	for _, rules := range []string{
		`[{"when":{"platform":["ios"]},"value":true}]`,
		`[{"when":{},"value":true,"note":"x"}]`,
		`[{"when":{"groups":"testers"},"value":true}]`,
	} {
		api.WantError(400, "bad_request", "POST", "/admin/feature-toggles", support.ToggleBody("badge", rules, 0))
	}
	api.WantError(404, "toggle_not_found", "GET", "/admin/feature-toggles/badge", "")
}

func TestUnreachableRuleGetsAWarning(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	created := api.Want(201, "POST", "/admin/feature-toggles", support.ToggleBody("badge", `[
		{"when":{"platforms":["ios"]},"value":true},
		{"when":{"platforms":["ios"],"groups":["testers"]},"value":false},
		{"when":{"ends_at":"2020-01-01T00:00:00Z"},"value":true}]`, 0))
	warnings := created["warnings"].(map[string]any)
	if len(warnings) != 2 || !strings.Contains(warnings["rules[1]"].(string), "above") || !strings.Contains(warnings["rules[2]"].(string), "ended") {
		t.Errorf("warnings = %v", warnings)
	}
	if again := api.Want(200, "GET", "/admin/feature-toggles/badge", ""); support.JSON(t, again) != support.JSON(t, created) {
		t.Errorf("read = %v, want %v", again, created)
	}
}

// The largest toggle that the rules allow fits into a request.
func TestLargestToggle(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	numbered := func(count int, text string) (items []string) {
		for i := range count {
			items = append(items, fmt.Sprintf("%s%03d", text, i))
		}
		return items
	}
	values := numbered(100, strings.Repeat("🎄", 997))
	api.Groups.Groups = numbered(20, strings.Repeat("g", 61))
	rule := map[string]any{"value": values[0], "when": map[string]any{
		"groups": api.Groups.Groups, "platforms": []string{"ios", "android_gms"}, "min_app_version": "1.2.3.4",
		"starts_at": "2030-01-01T00:00:00Z", "ends_at": "2031-01-01T00:00:00Z",
	}}
	api.Want(201, "POST", "/admin/feature-toggles", support.JSON(t, map[string]any{
		"name": strings.Repeat("n", 64), "category": "seasonal", "description": strings.Repeat("🎄", 1000), "type": "string",
		"allowed_values": values, "default": values[0], "rules": slices.Repeat([]any{rule}, 50), "owner": strings.Repeat("🎄", 100),
	}))
	api.WantError(413, "too_large", "POST", "/admin/feature-toggles", `{"name":"`+strings.Repeat("x", 1<<20)+`"}`)
}
