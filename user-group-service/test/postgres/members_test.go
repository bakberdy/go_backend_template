package postgres_test

import (
	"bytes"
	"strings"
	"testing"

	"user-group-service/internal/group"
)

func TestGroupsOfUser(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t, "testers", "premium", "old", "empty")
	for _, key := range []string{"testers", "premium", "old"} {
		load(t, store, key, group.ModeAdd, "a b")
	}
	if _, err := store.ArchiveGroup(t.Context(), "old", by); err != nil {
		t.Fatal(err)
	}
	for user, want := range map[string]string{"a": "premium testers", "A": "", "stranger": ""} {
		if keys, err := store.GroupsOfUser(t.Context(), user); err != nil || strings.Join(keys, " ") != want {
			t.Errorf("groups of %s = %v, want %q, error %v", user, keys, want, err)
		}
	}
}

func TestMembersAfter(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t, "testers", "others")
	load(t, store, "testers", group.ModeAdd, "б a B 10 9")
	load(t, store, "others", group.ModeAdd, "x")
	for _, tt := range []struct {
		cursor string
		limit  int
		want   string
	}{
		// The order is the order of bytes, the same on every server.
		{"", 10, "10 9 B a б"},
		{"", 2, "10 9"},
		{"9", 2, "B a"},
		{"C", 10, "a б"},
		{"б", 10, ""},
	} {
		if ids, err := store.MembersAfter(t.Context(), "testers", tt.cursor, tt.limit); err != nil || strings.Join(ids, " ") != tt.want {
			t.Errorf("after %q, limit %d: %v, want %q, error %v", tt.cursor, tt.limit, ids, tt.want, err)
		}
	}
}

func TestWriteMembers(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t, "testers", "empty")
	load(t, store, "testers", group.ModeAdd, "b a B")
	for key, want := range map[string]string{"testers": "B\na\nb\n", "empty": ""} {
		var file bytes.Buffer
		if err := store.WriteMembers(t.Context(), key, &file, by); err != nil || file.String() != want {
			t.Errorf("file of %s = %q, want %q, error %v", key, file.String(), want, err)
		}
	}
}
