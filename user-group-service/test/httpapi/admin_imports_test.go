package httpapi_test

import (
	"strings"
	"testing"

	"user-group-service/test/support"
)

func TestImport(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	api.CreateGroup("testers")

	preview := api.Upload(201, "testers", "add", "a\nb\nb\n")
	if preview["mode"] != "add" || preview["status"] != "pending" || preview["file_ids"] != 2.0 || preview["added"] != 2.0 ||
		preview["removed"] != 0.0 || preview["unchanged"] != 0.0 || preview["confirmed_at"] != nil {
		t.Errorf("preview = %v", preview)
	}
	if g := api.Want(200, "GET", "/admin/groups/testers", ""); g["member_count"] != 0.0 {
		t.Errorf("group before the confirmation = %v", g)
	}

	confirmed := api.Want(200, "POST", support.ConfirmPath(preview), "")
	if confirmed["status"] != "confirmed" || confirmed["confirmed_at"] == nil {
		t.Errorf("confirmed = %v", confirmed)
	}
	if g := api.Want(200, "GET", "/admin/groups/testers", ""); g["member_count"] != 2.0 || g["revision"] != 1.0 {
		t.Errorf("group after the confirmation = %v", g)
	}
	api.WantError(409, "import_confirmed", "POST", support.ConfirmPath(preview), "")
	api.WantError(404, "import_not_found", "POST", "/admin/groups/testers/imports/unknown/confirm", "")

	stale := api.Upload(201, "testers", "add", "c")
	api.Load("testers", "remove", "a")
	api.WantError(409, "import_stale", "POST", support.ConfirmPath(stale), "")
}

func TestListImports(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	api.CreateGroup("testers")
	api.WantBody("/admin/groups/testers/imports", `{"imports":[]}`)
	api.Load("testers", "add", "a")
	pending := api.Upload(201, "testers", "remove", "a")

	imports := api.Want(200, "GET", "/admin/groups/testers/imports", "")["imports"].([]any)
	if len(imports) != 2 {
		t.Fatalf("imports = %v", imports)
	}
	newest := imports[0].(map[string]any)
	if newest["id"] != pending["id"] || newest["created_by"].(map[string]any)["name"] != "Test Person" {
		t.Errorf("newest import = %v", newest)
	}
}

func TestUploadErrors(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	api.CreateGroup("testers")
	for _, tt := range []struct {
		name, mode, file string
		status           int
		code             string
	}{
		{"unknown mode", "merge", "a", 400, "invalid_mode"},
		{"empty file", "replace", "\n", 422, "empty_file"},
		{"too many IDs", "add", strings.Repeat("a\n", 1_000_001), 413, "too_many_ids"},
		{"more than 50 MB", "add", strings.Repeat(strings.Repeat(" ", 1023)+"\n", 50*1024+1), 413, "too_large"},
	} {
		if answer := api.Upload(tt.status, "testers", tt.mode, tt.file); answer["code"] != tt.code {
			t.Errorf("%s: %v", tt.name, answer)
		}
	}
	api.WantError(415, "unsupported_type", "POST", "/admin/groups/testers/imports?mode=add", "a")
	if imports := api.Want(200, "GET", "/admin/groups/testers/imports", "")["imports"].([]any); len(imports) != 0 {
		t.Errorf("wrong files left imports: %v", imports)
	}
}
