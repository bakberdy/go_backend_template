package app_test

import (
	"strings"
	"testing"
	"time"

	"user-group-service/internal/group"
	"user-group-service/internal/postgres"
	"user-group-service/test/support"
)

func TestExpiredImportsAreDeleted(t *testing.T) {
	t.Parallel()
	pool := support.Database(t)
	store, by := postgres.NewStore(pool), group.Actor{ID: "u-1", Name: "Test Person"}
	if _, err := store.CreateGroup(t.Context(), group.Group{Key: "testers", Name: "Testers"}, by); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := store.CreateImport(t.Context(), "testers", group.ModeAdd, strings.NewReader("a\n"), by); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(t.Context(), `UPDATE imports SET created_at = now() - interval '25 hours'
		WHERE id = (SELECT id FROM imports LIMIT 1)`); err != nil {
		t.Fatal(err)
	}

	start(t, map[string]string{
		"ENVIRONMENT": "development", "AUTH_MODE": "none", "DATABASE_URL": pool.Config().ConnString(),
	})
	var count int
	for range 100 {
		imports, err := store.Imports(t.Context(), "testers")
		if err != nil {
			t.Fatal(err)
		}
		if count = len(imports); count == 1 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Errorf("%d imports are left, want only the new one", count)
}
