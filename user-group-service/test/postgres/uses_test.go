package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"user-group-service/internal/group"
	"user-group-service/internal/postgres"
)

// uses returns every saved use as service/item/group, sorted.
func uses(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var all []string
	if err := pool.QueryRow(t.Context(), `SELECT coalesce(array_agg(service || '/' || item || '/' || group_key
		ORDER BY service, item, group_key), '{}') FROM group_uses`).Scan(&all); err != nil {
		t.Fatal(err)
	}
	return strings.Join(all, " ")
}

func addUses(t *testing.T, store *postgres.Store, service, item string, keys ...string) {
	t.Helper()
	if err := store.AddUses(t.Context(), service, item, keys); err != nil {
		t.Fatal(err)
	}
}

func TestAddUses(t *testing.T) {
	t.Parallel()
	store, pool := newStore(t, "testers", "premium", "old")
	if _, err := store.ArchiveGroup(t.Context(), "old", by); err != nil {
		t.Fatal(err)
	}
	addUses(t, store, "toggles", "badge", "testers")
	addUses(t, store, "toggles", "badge", "premium", "testers") // again, and one more
	addUses(t, store, "toggles", "profile", "testers")
	addUses(t, store, "pushes", "badge", "testers")
	const want = "pushes/badge/testers toggles/badge/premium toggles/badge/testers toggles/profile/testers"
	if got := uses(t, pool); got != want {
		t.Errorf("uses = %q, want %q", got, want)
	}

	err := store.AddUses(t.Context(), "toggles", "new", []string{"unknown", "testers", "old", "unknown"})
	var unknown group.UnknownGroupsError
	if !errors.As(err, &unknown) || !slices.Equal(unknown, []string{"old", "unknown"}) {
		t.Errorf("error = %v, want the archived and the unknown group", err)
	}
	if got := uses(t, pool); got != want {
		t.Errorf("a refused request left uses: %q", got)
	}
}

func TestReplaceUses(t *testing.T) {
	t.Parallel()
	store, pool := newStore(t, "testers", "premium", "old")
	if _, err := store.ArchiveGroup(t.Context(), "old", by); err != nil {
		t.Fatal(err)
	}
	addUses(t, store, "toggles", "badge", "testers", "premium")
	addUses(t, store, "toggles", "gone", "testers")
	addUses(t, store, "pushes", "gone", "testers")

	unknown, err := store.ReplaceUses(t.Context(), "toggles", map[string][]string{
		"badge": {"premium", "old"}, "profile": {"testers", "unknown", "old"},
	})
	if err != nil || !slices.Equal(unknown, []string{"old", "unknown"}) {
		t.Errorf("unknown groups = %v, error %v", unknown, err)
	}
	if got, want := uses(t, pool), "pushes/gone/testers toggles/badge/premium toggles/profile/testers"; got != want {
		t.Errorf("uses = %q, want %q", got, want)
	}

	if unknown, err := store.ReplaceUses(t.Context(), "toggles", map[string][]string{}); err != nil || len(unknown) != 0 {
		t.Errorf("unknown groups = %v, error %v", unknown, err)
	}
	if got, want := uses(t, pool), "pushes/gone/testers"; got != want {
		t.Errorf("uses after an empty list = %q, want %q", got, want)
	}
}

func TestGroupInUseStaysActive(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t, "testers")
	addUses(t, store, "toggles", "profile", "testers")
	addUses(t, store, "toggles", "badge", "testers")
	addUses(t, store, "pushes", "welcome", "testers")

	_, err := store.ArchiveGroup(t.Context(), "testers", by)
	var inUse group.InUseError
	want := []group.Use{{Service: "pushes", Item: "welcome"}, {Service: "toggles", Item: "badge"}, {Service: "toggles", Item: "profile"}}
	if !errors.As(err, &inUse) || !slices.Equal(inUse, want) {
		t.Errorf("error = %v with %v, want %v", err, inUse, want)
	}
	if g, err := store.Group(t.Context(), "testers"); err != nil || g.Archived {
		t.Errorf("group = %+v, error %v", g, err)
	}
	if events, err := store.History(t.Context(), "testers"); err != nil || len(events) != 1 {
		t.Errorf("history = %v, error %v", events, err)
	}

	for _, service := range []string{"toggles", "pushes"} {
		if _, err := store.ReplaceUses(t.Context(), service, map[string][]string{}); err != nil {
			t.Fatal(err)
		}
	}
	if g, err := store.ArchiveGroup(t.Context(), "testers", by); err != nil || !g.Archived {
		t.Errorf("a group without uses can't be archived: %+v, error %v", g, err)
	}
}

func TestInUseListsFirst100(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t, "testers")
	all := map[string][]string{}
	for i := range 101 {
		all[fmt.Sprintf("item-%03d", i)] = []string{"testers"}
	}
	if _, err := store.ReplaceUses(t.Context(), "toggles", all); err != nil {
		t.Fatal(err)
	}
	_, err := store.ArchiveGroup(t.Context(), "testers", by)
	var inUse group.InUseError
	if !errors.As(err, &inUse) || len(inUse) != 100 || inUse[99].Item != "item-099" {
		t.Errorf("%d uses, error %v", len(inUse), err)
	}
}

// during runs change in a transaction and calls meanwhile before it is saved.
// It returns what meanwhile returns.
func during(t *testing.T, pool *pgxpool.Pool, change string, meanwhile func() error) error {
	t.Helper()
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(t.Context())
	if _, err := tx.Exec(t.Context(), change); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() { result <- meanwhile() }()
	select {
	case err := <-result:
		t.Errorf("didn't wait for the other change, error %v", err)
		return err
	case <-time.After(300 * time.Millisecond):
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	return <-result
}

func TestArchiveSeesAUseOfTheSameMoment(t *testing.T) {
	t.Parallel()
	store, pool := newStore(t, "testers")
	err := during(t, pool, `INSERT INTO group_uses (service, item, group_key)
		SELECT 'toggles', 'badge', key FROM groups WHERE key = 'testers' FOR KEY SHARE`, func() error {
		_, err := store.ArchiveGroup(t.Context(), "testers", by)
		return err
	})
	var inUse group.InUseError
	if !errors.As(err, &inUse) || len(inUse) != 1 {
		t.Errorf("error = %v, want an InUseError", err)
	}
}

func TestUseSeesAnArchiveOfTheSameMoment(t *testing.T) {
	t.Parallel()
	store, pool := newStore(t, "testers")
	err := during(t, pool, `WITH locked AS (SELECT key FROM groups WHERE key = 'testers' FOR UPDATE)
		UPDATE groups SET archived = true FROM locked WHERE groups.key = locked.key`, func() error {
		return store.AddUses(t.Context(), "toggles", "badge", []string{"testers"})
	})
	var unknown group.UnknownGroupsError
	if !errors.As(err, &unknown) {
		t.Errorf("error = %v, want an UnknownGroupsError", err)
	}
}

// Whatever the order, a group is never archived and in use.
func TestUsesAndArchivesAtOnce(t *testing.T) {
	t.Parallel()
	const groups = 20
	keys := make([]string, groups)
	for i := range keys {
		keys[i] = fmt.Sprintf("group_%02d", i)
	}
	store, pool := newStore(t, keys...)
	var wait sync.WaitGroup
	for i, key := range keys {
		wait.Go(func() {
			_, err := store.ArchiveGroup(t.Context(), key, by)
			if inUse := (group.InUseError)(nil); err != nil && !errors.As(err, &inUse) {
				t.Errorf("archive: %v", err)
			}
		})
		wait.Go(func() {
			// The groups come in another order each time, which must not end in a deadlock.
			other := keys[(i*7+3)%groups]
			err := store.AddUses(t.Context(), "toggles", fmt.Sprint("item-", i), []string{other, key})
			if unknown := (group.UnknownGroupsError)(nil); err != nil && !errors.As(err, &unknown) {
				t.Errorf("add uses: %v", err)
			}
		})
	}
	wait.Wait()
	var broken int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM group_uses u JOIN groups g ON g.key = u.group_key
		WHERE g.archived`).Scan(&broken); err != nil || broken != 0 {
		t.Errorf("%d archived groups are in use, error %v", broken, err)
	}
}

func TestRequestsOfOneServiceAtOnce(t *testing.T) {
	t.Parallel()
	store, pool := newStore(t, "a", "b", "c")
	var wait sync.WaitGroup
	for i := range 20 {
		wait.Go(func() {
			lists := []map[string][]string{{"x": {"a", "b"}, "y": {"c"}}, {"y": {"c", "b", "a"}}}
			if _, err := store.ReplaceUses(t.Context(), "toggles", lists[i%2]); err != nil {
				t.Error(err)
			}
		})
	}
	wait.Wait()
	// The result is one of the lists, never a mixture.
	if got := uses(t, pool); got != "toggles/x/a toggles/x/b toggles/y/c" && got != "toggles/y/a toggles/y/b toggles/y/c" {
		t.Errorf("uses = %q", got)
	}
}

// The import of a large file takes many seconds. A change in another service
// must not fail because of it.
func TestUseDoesNotWaitForAnImport(t *testing.T) {
	t.Parallel()
	store, pool := newStore(t, "testers")
	imp := upload(t, store, "testers", group.ModeAdd, "a b")

	// The import stops at this member until the transaction ends.
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(t.Context())
	if _, err := tx.Exec(t.Context(), `INSERT INTO group_members (group_key, user_id) VALUES ('testers', 'b')`); err != nil {
		t.Fatal(err)
	}
	confirmed := make(chan error, 1)
	go func() {
		_, err := store.ConfirmImport(t.Context(), "testers", imp.ID, longAgo, by)
		confirmed <- err
	}()
	time.Sleep(300 * time.Millisecond)

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := store.AddUses(ctx, "toggles", "badge", []string{"testers"}); err != nil {
		t.Errorf("add a use during an import: %v", err)
	}
	select {
	case err := <-confirmed:
		t.Errorf("the import ended too early, error %v", err)
	default:
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := <-confirmed; err != nil {
		t.Errorf("import: %v", err)
	}
}
