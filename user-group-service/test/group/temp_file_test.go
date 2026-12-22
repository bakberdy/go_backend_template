package group_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"user-group-service/internal/group"
	"user-group-service/test/support"
)

// User IDs must not stay on the disk of the server.
func TestNoTempFileStays(t *testing.T) {
	folder := t.TempDir()
	t.Setenv("TMPDIR", folder)
	files := func() int {
		entries, err := os.ReadDir(folder)
		if err != nil {
			t.Fatal(err)
		}
		return len(entries)
	}
	store := &support.FakeStore{Current: group.Group{Key: "testers"}, MemberIDs: []string{"a"}}
	service := group.NewService(store)

	for _, file := range []string{"a\n", "a b\n", ""} {
		_, _ = service.Upload(t.Context(), "testers", group.ModeAdd, strings.NewReader(file), by)
		if count := files(); count != 0 {
			t.Errorf("%d files stay after uploading %q", count, file)
		}
	}

	file, err := service.Download(t.Context(), "testers", by)
	if err != nil {
		t.Fatal(err)
	}
	if count := files(); count != 1 {
		t.Errorf("%d files during a download, want 1", count)
	}
	if err := file.Close(); err != nil || files() != 0 {
		t.Errorf("%d files stay after a download, error %v", files(), err)
	}

	store.Err = errors.New("database is down")
	if _, err := service.Download(t.Context(), "testers", by); !errors.Is(err, store.Err) || files() != 0 {
		t.Errorf("%d files stay after a failed download, error %v", files(), err)
	}
}
