package group_test

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"user-group-service/internal/group"
	"user-group-service/test/support"
)

func TestMemberStates(t *testing.T) {
	checkStates(t, "members", group.ErrNotFound, func(s *group.Service, key string) error {
		_, _, err := s.Members(t.Context(), key, "", 0)
		return err
	})
	checkStates(t, "download", nil, func(s *group.Service, key string) error {
		file, err := s.Download(t.Context(), key, by)
		if err != nil {
			return err
		}
		return file.Close()
	})
}

func TestMemberPages(t *testing.T) {
	service := group.NewService(&support.FakeStore{
		Current: group.Group{Key: "testers"}, MemberIDs: []string{"a", "b", "c", "d", "e"},
	})
	for _, tt := range []struct {
		name, cursor string
		limit        int
		want, next   string
	}{
		{"first page", "", 2, "a b", "b"},
		{"next page", "b", 2, "c d", "d"},
		{"last page", "d", 2, "e", ""},
		{"full last page", "c", 2, "d e", ""},
		{"after the end", "e", 2, "", ""},
		{"largest page", "", 10_000, "a b c d e", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ids, next, err := service.Members(t.Context(), "testers", tt.cursor, tt.limit)
			if err != nil || strings.Join(ids, " ") != tt.want || next != tt.next {
				t.Errorf("got %v, next %q, error %v", ids, next, err)
			}
		})
	}
}

func TestDefaultPageHas1000Members(t *testing.T) {
	store := &support.FakeStore{Current: group.Group{Key: "testers"}}
	for i := range 1001 {
		store.MemberIDs = append(store.MemberIDs, fmt.Sprintf("%04d", i))
	}
	ids, next, err := group.NewService(store).Members(t.Context(), "testers", "", 0)
	if err != nil || len(ids) != 1000 || next != "0999" {
		t.Errorf("got %d members, next %q, error %v", len(ids), next, err)
	}
}

func TestMembersRefusesWrongPage(t *testing.T) {
	service := group.NewService(&support.FakeStore{Current: group.Group{Key: "testers"}})
	for _, tt := range []struct {
		cursor string
		limit  int
		wrong  string
	}{
		{"", -1, "limit"}, {"", 10_001, "limit"}, {"a b", 1, "cursor"}, {"\xff", 1, "cursor"},
	} {
		_, _, err := service.Members(t.Context(), "testers", tt.cursor, tt.limit)
		if wrong := wrongFields(err); !slices.Equal(wrong, []string{tt.wrong}) {
			t.Errorf("cursor %q, limit %d: error %v", tt.cursor, tt.limit, err)
		}
	}
}

func TestGroupsOf(t *testing.T) {
	service := group.NewService(&support.FakeStore{Current: group.Group{Key: "testers"}, MemberIDs: []string{"a"}})
	for user, want := range map[string]string{"a": "testers", "stranger": ""} {
		if keys, err := service.GroupsOf(t.Context(), user); err != nil || strings.Join(keys, " ") != want {
			t.Errorf("groups of %q = %v, error %v", user, keys, err)
		}
	}
	for _, user := range []string{"", "a b", "\xff", "a\x00", strings.Repeat("a", 129)} {
		if _, err := service.GroupsOf(t.Context(), user); !errors.Is(err, group.ErrInvalidUserID) {
			t.Errorf("groups of %q: error %v, want ErrInvalidUserID", user, err)
		}
	}
}

func TestDownload(t *testing.T) {
	service := group.NewService(&support.FakeStore{Current: group.Group{Key: "testers"}, MemberIDs: []string{"a", "b"}})
	file, err := service.Download(t.Context(), "testers", by)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if data, err := io.ReadAll(file); err != nil || string(data) != "a\nb\n" {
		t.Errorf("file = %q, error %v", data, err)
	}
}
