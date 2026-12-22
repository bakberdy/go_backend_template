package group_test

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"user-group-service/internal/group"
	"user-group-service/test/support"
)

var by = group.Actor{ID: "u-1", Name: "Test Person"}

// checkStates calls an operation for a group that doesn't exist and for an
// archived one, and compares the error of the archived one.
func checkStates(t *testing.T, name string, wantArchived error, operation func(s *group.Service, key string) error) {
	t.Helper()
	service := group.NewService(&support.FakeStore{Current: group.Group{Key: "old", Archived: true}})
	for _, key := range []string{"unknown", "Not a key", ""} {
		if err := operation(service, key); !errors.Is(err, group.ErrNotFound) {
			t.Errorf("%s of group %q = %v, want ErrNotFound", name, key, err)
		}
	}
	if err := operation(service, "old"); !errors.Is(err, wantArchived) {
		t.Errorf("%s of an archived group = %v, want %v", name, err, wantArchived)
	}
}

func TestGroupStates(t *testing.T) {
	checkStates(t, "get", nil, func(s *group.Service, key string) error {
		_, err := s.Get(t.Context(), key)
		return err
	})
	checkStates(t, "get for other services", group.ErrNotFound, func(s *group.Service, key string) error {
		_, err := s.GetActive(t.Context(), key)
		return err
	})
	checkStates(t, "update", group.ErrArchived, func(s *group.Service, key string) error {
		_, err := s.Update(t.Context(), key, "Name", "", by)
		return err
	})
	checkStates(t, "archive", group.ErrArchived, func(s *group.Service, key string) error {
		_, err := s.Archive(t.Context(), key, by)
		return err
	})
}

func TestCreateChecksFields(t *testing.T) {
	letters := func(count int) string { return strings.Repeat("я", count) }
	tests := []struct {
		name              string
		key, title, about string
		wrong             []string
	}{
		{name: "shortest", key: "a", title: "A"},
		{name: "longest", key: strings.Repeat("k", 64), title: letters(100), about: letters(1000)},
		{name: "digits and underscores", key: "ios_17_beta2", title: "iOS"},
		{name: "nothing", wrong: []string{"key", "name"}},
		{name: "too long", key: strings.Repeat("k", 65), title: letters(101), about: letters(1001), wrong: []string{"description", "key", "name"}},
		{name: "name of spaces", key: "a", title: " \t", wrong: []string{"name"}},
		{name: "key with a capital", key: "Testers", title: "A", wrong: []string{"key"}},
		{name: "key starts with a digit", key: "1a", title: "A", wrong: []string{"key"}},
		{name: "key with two underscores", key: "a__b", title: "A", wrong: []string{"key"}},
		{name: "key ends with an underscore", key: "a_", title: "A", wrong: []string{"key"}},
		{name: "key with a line break", key: "a\n", title: "A", wrong: []string{"key"}},
		{name: "text the database can't hold", key: "a", title: "A\x00", about: "\xff", wrong: []string{"description", "name"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &support.FakeStore{}
			_, err := group.NewService(store).Create(t.Context(), tt.key, tt.title, tt.about, by)
			if wrong := wrongFields(err); !slices.Equal(wrong, tt.wrong) {
				t.Errorf("wrong fields = %v, want %v (error %v)", wrong, tt.wrong, err)
			}
			if saved := store.Saved != nil; saved != (tt.wrong == nil) {
				t.Errorf("saved = %v", saved)
			}
		})
	}
}

func TestUpdateChecksFields(t *testing.T) {
	store := &support.FakeStore{Current: group.Group{Key: "testers"}}
	service := group.NewService(store)
	_, err := service.Update(t.Context(), "testers", "", strings.Repeat("a", 1001), by)
	if wrong := wrongFields(err); !slices.Equal(wrong, []string{"description", "name"}) || store.Saved != nil {
		t.Errorf("wrong fields = %v, saved %v", wrong, store.Saved)
	}
	if _, err := service.Update(t.Context(), "testers", "QA", "", by); err != nil || store.Saved.Name != "QA" {
		t.Errorf("saved %v, error %v", store.Saved, err)
	}
}

func TestListRefusesWrongText(t *testing.T) {
	_, err := group.NewService(&support.FakeStore{}).List(t.Context(), false, "\xff")
	if wrong := wrongFields(err); !slices.Equal(wrong, []string{"search"}) {
		t.Errorf("error = %v", err)
	}
}

// wrongFields returns the sorted field names of a ValidationError.
func wrongFields(err error) []string {
	var problems group.ValidationError
	errors.As(err, &problems)
	return slices.Sorted(maps.Keys(problems))
}
