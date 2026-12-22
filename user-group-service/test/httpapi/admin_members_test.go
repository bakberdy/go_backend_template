package httpapi_test

import (
	"testing"

	"user-group-service/test/support"
)

func TestDownloadMembers(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	api.CreateGroup("testers")
	api.Load("testers", "add", "b\na\nc\n")

	file := api.Send("GET", "/admin/groups/testers/members.txt", "", "Accept-Encoding", "identity")
	if file.Status != 200 || file.Body != "a\nb\nc" { // Send cuts the last line break
		t.Fatalf("file = %d %q", file.Status, file.Body)
	}
	for name, want := range map[string]string{
		"Content-Type":        "text/plain; charset=utf-8",
		"Content-Disposition": `attachment; filename="testers.txt"`,
		"Content-Length":      "6",
		"Cache-Control":       "no-store",
	} {
		if got := file.Header.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}

	// A downloaded file uploads again without changes.
	again := api.Upload(201, "testers", "replace", file.Body)
	if again["added"] != 0.0 || again["removed"] != 0.0 || again["unchanged"] != 3.0 {
		t.Errorf("preview = %v", again)
	}
	api.WantError(404, "group_not_found", "GET", "/admin/groups/unknown/members.txt", "")
}
