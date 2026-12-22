package postgres_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"user-group-service/internal/group"
	"user-group-service/internal/postgres"
	"user-group-service/test/support"
)

var by = group.Actor{ID: "u-1", Name: "Test Person"}

// newStore returns a store on an empty database that has groups with these keys.
func newStore(t *testing.T, keys ...string) (*postgres.Store, *pgxpool.Pool) {
	t.Helper()
	pool := support.Database(t)
	store := postgres.NewStore(pool)
	for _, key := range keys {
		if _, err := store.CreateGroup(t.Context(), group.Group{Key: key, Name: "Group"}, by); err != nil {
			t.Fatal(err)
		}
	}
	return store, pool
}

func TestGroupLife(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	check := func(step string, g group.Group, err error, name string, archived bool) {
		t.Helper()
		saved, readErr := store.Group(t.Context(), "testers")
		if err != nil || readErr != nil || saved != g {
			t.Fatalf("%s: got %+v, saved %+v, errors %v, %v", step, g, saved, err, readErr)
		}
		if g.Key != "testers" || g.Name != name || g.Description != "About "+name || g.Archived != archived || g.CreatedAt.IsZero() {
			t.Fatalf("%s: got %+v", step, g)
		}
	}
	g, err := store.CreateGroup(t.Context(), group.Group{Key: "testers", Name: "Testers", Description: "About Testers"}, by)
	check("create", g, err, "Testers", false)
	g, err = store.UpdateGroup(t.Context(), group.Group{Key: "testers", Name: "QA", Description: "About QA"}, by)
	check("update", g, err, "QA", false)
	g, err = store.ArchiveGroup(t.Context(), "testers", by)
	check("archive", g, err, "QA", true)

	if _, err := store.UpdateGroup(t.Context(), group.Group{Key: "testers", Name: "New"}, by); !errors.Is(err, group.ErrArchived) {
		t.Errorf("update an archived group: %v", err)
	}
	if _, err := store.ArchiveGroup(t.Context(), "testers", by); !errors.Is(err, group.ErrArchived) {
		t.Errorf("archive twice: %v", err)
	}
	if _, err := store.CreateGroup(t.Context(), group.Group{Key: "testers", Name: "New"}, by); !errors.Is(err, group.ErrKeyTaken) {
		t.Errorf("take the key of an archived group: %v", err)
	}
	if _, err := store.Group(t.Context(), "unknown"); !errors.Is(err, group.ErrNotFound) {
		t.Errorf("read an unknown group: %v", err)
	}
}

func TestListGroups(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t, "old")
	for key, name := range map[string]string{"ios": "Apple Fans", "beta_testers": "Beta", "android": "Robots 100%"} {
		if _, err := store.CreateGroup(t.Context(), group.Group{Key: key, Name: name}, by); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.ArchiveGroup(t.Context(), "old", by); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		archived     bool
		search, want string
	}{
		{false, "", "android beta_testers ios"},
		{true, "", "old"},
		{false, "BETA", "beta_testers"},
		{false, "fans", "ios"},
		// % and _ are ordinary characters, not wildcards.
		{false, "%", "android"},
		{false, "_", "beta_testers"},
		{false, "nothing", ""},
	} {
		groups, err := store.ListGroups(t.Context(), tt.archived, tt.search)
		var keys []string
		for _, g := range groups {
			keys = append(keys, g.Key)
		}
		if got := strings.Join(keys, " "); err != nil || got != tt.want {
			t.Errorf("archived %v, search %q: got %q, want %q, error %v", tt.archived, tt.search, got, tt.want, err)
		}
	}
}
