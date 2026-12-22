package postgres_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"feature-toggle-service/internal/postgres"
	"feature-toggle-service/internal/toggle"
	"feature-toggle-service/test/support"
)

var by = toggle.Actor{ID: "u-1", Name: "Test Person"}

// newStore returns a store with an empty database that has the categories
// seasonal and payments.
func newStore(t *testing.T) (*postgres.Store, *pgxpool.Pool) {
	t.Helper()
	pool := support.Database(t)
	store := postgres.NewStore(pool)
	for _, key := range []string{"seasonal", "payments"} {
		if _, err := store.CreateCategory(t.Context(), toggle.Category{Key: key, Name: key}); err != nil {
			t.Fatal(err)
		}
	}
	return store, pool
}

// save saves a toggle as one change and returns what was saved.
func save(t *testing.T, store *postgres.Store, after toggle.Toggle) (saved toggle.Toggle) {
	t.Helper()
	err := store.Exclusive(t.Context(), func(tx toggle.Transaction) error {
		var before *toggle.Toggle
		if current, err := tx.Toggle(t.Context(), after.Name); err == nil {
			before = &current
		} else if !errors.Is(err, toggle.ErrNotFound) {
			return err
		}
		var err error
		saved, err = tx.Save(t.Context(), before, after, by)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

// boolToggle is a toggle without rules.
func boolToggle(name string) toggle.Toggle {
	return toggle.Toggle{
		Name: name, Category: "seasonal", Type: toggle.TypeBool, Default: toggle.ValueOf(false), Rules: []toggle.Rule{}, Owner: "mobile",
	}
}

// Two stores are two instances of the service.
func TestChangesOfTwoInstancesNeverOverlap(t *testing.T) {
	t.Parallel()
	first, pool := newStore(t)
	stores := []*postgres.Store{first, postgres.NewStore(pool)}
	var running atomic.Int32
	seen := make([]bool, 40)
	var wait sync.WaitGroup
	for i := range 40 {
		wait.Go(func() {
			err := stores[i%2].Exclusive(t.Context(), func(tx toggle.Transaction) error {
				if running.Add(1) != 1 {
					t.Error("two changes run at the same time")
				}
				defer running.Add(-1)
				if seen[tx.Revision()] {
					t.Errorf("revision %d was given out twice", tx.Revision())
				}
				seen[tx.Revision()] = true
				_, err := tx.Save(t.Context(), nil, boolToggle("badge"), by)
				return err
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
	wait.Wait()
	if revision, err := first.Revision(t.Context()); err != nil || revision != 40 {
		t.Errorf("revision = %d after 40 changes, error %v", revision, err)
	}
}

func TestFailedChangeLeavesNothing(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	save(t, store, boolToggle("badge"))
	broken := errors.New("broken")
	err := store.Exclusive(t.Context(), func(tx toggle.Transaction) error {
		if _, err := tx.Save(t.Context(), nil, boolToggle("new"), by); err != nil {
			t.Error(err)
		}
		return broken
	})
	if !errors.Is(err, broken) {
		t.Errorf("error = %v, want %v", err, broken)
	}
	if _, err := store.Toggle(t.Context(), "new"); !errors.Is(err, toggle.ErrNotFound) {
		t.Errorf("the toggle of a failed change exists, error %v", err)
	}
	if revision, err := store.Revision(t.Context()); err != nil || revision != 1 {
		t.Errorf("revision = %d, want 1, error %v", revision, err)
	}
}

// Changes that wait for each other must leave connections for everything else.
func TestWaitingChangesLeaveConnections(t *testing.T) {
	t.Parallel()
	_, pool := newStore(t)
	config := pool.Config()
	config.MaxConns = 2
	small, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	defer small.Close()
	store := postgres.NewStore(small)

	release, started := make(chan struct{}), make(chan struct{})
	var wait sync.WaitGroup
	wait.Go(func() {
		_ = store.Exclusive(t.Context(), func(toggle.Transaction) error { close(started); <-release; return nil })
	})
	<-started
	waiting, stopWaiting := context.WithCancel(t.Context())
	for range 5 {
		wait.Go(func() {
			err := store.Exclusive(waiting, func(toggle.Transaction) error { return nil })
			if !errors.Is(err, context.Canceled) {
				t.Errorf("error of a change that stopped waiting = %v", err)
			}
		})
	}
	time.Sleep(100 * time.Millisecond)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if _, _, err := store.ActiveToggles(ctx); err != nil {
		t.Errorf("no connection is left: %v", err)
	}
	stopWaiting()
	time.Sleep(50 * time.Millisecond)
	close(release)
	wait.Wait()
}
