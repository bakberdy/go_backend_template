package group_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"user-group-service/internal/group"
	"user-group-service/test/support"
)

func TestImportStates(t *testing.T) {
	checkStates(t, "upload", group.ErrArchived, func(s *group.Service, key string) error {
		_, err := s.Upload(t.Context(), key, group.ModeAdd, strings.NewReader("a"), by)
		return err
	})
	checkStates(t, "confirm", group.ErrArchived, func(s *group.Service, key string) error {
		_, err := s.Confirm(t.Context(), key, "import-1", by)
		return err
	})
	checkStates(t, "imports", nil, func(s *group.Service, key string) error {
		_, err := s.Imports(t.Context(), key)
		return err
	})
}

func TestUploadModes(t *testing.T) {
	for mode, want := range map[group.Mode]error{
		group.ModeAdd: nil, group.ModeRemove: nil, group.ModeReplace: nil,
		"": group.ErrInvalidMode, "merge": group.ErrInvalidMode, "ADD": group.ErrInvalidMode,
	} {
		store := &support.FakeStore{Current: group.Group{Key: "testers"}}
		_, err := group.NewService(store).Upload(t.Context(), "testers", mode, strings.NewReader("a"), by)
		if !errors.Is(err, want) || (store.Uploaded != nil) != (want == nil) {
			t.Errorf("mode %q: error %v, want %v", mode, err, want)
		}
	}
}

func TestImportsLive24Hours(t *testing.T) {
	store := &support.FakeStore{Current: group.Group{Key: "testers"}}
	service := group.NewService(store)
	check := func(name string, err error) {
		t.Helper()
		age := time.Since(store.NotBefore)
		if err != nil || age < 24*time.Hour || age > 24*time.Hour+time.Minute {
			t.Errorf("%s uses an age limit of %s, error %v", name, age, err)
		}
		store.NotBefore = time.Time{}
	}
	_, err := service.Confirm(t.Context(), "testers", "import-1", by)
	check("confirm", err)
	_, err = service.DeleteExpiredImports(t.Context())
	check("cleanup", err)
}
