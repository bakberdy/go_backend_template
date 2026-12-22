package postgres_test

import (
	"errors"
	"math"
	"testing"
	"time"

	"feature-toggle-service/internal/toggle"
	"feature-toggle-service/test/support"
)

func TestHistory(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	created := save(t, store, support.ParseJSON[toggle.Toggle](t, support.SeasonalAnimation))
	save(t, store, boolToggle("other"))
	next := created
	next.Archived = true
	archived := save(t, store, next)

	changes, err := store.History(t.Context(), "seasonal_animation", math.MaxInt64)
	if err != nil || len(changes) != 2 {
		t.Fatalf("%d changes, error %v, want 2", len(changes), err)
	}
	last, first := changes[0], changes[1]
	if last.Revision != 3 || last.Before == nil || support.JSON(t, last.Before) != support.JSON(t, created) || support.JSON(t, last.After) != support.JSON(t, archived) {
		t.Errorf("last change = %s", support.JSON(t, last))
	}
	if first.Revision != 1 || first.Before != nil || support.JSON(t, first.After) != support.JSON(t, created) {
		t.Errorf("first change = %s", support.JSON(t, first))
	}
	if last.By != by || time.Since(last.At).Abs() > time.Minute || last.At.Before(first.At) {
		t.Errorf("last change by %+v at %s, first at %s", last.By, last.At, first.At)
	}
	if changes, err := store.History(t.Context(), "seasonal_animation", 3); err != nil || len(changes) != 1 || changes[0].Revision != 1 {
		t.Errorf("history before 3 = %v, error %v", changes, err)
	}
}

func TestHistoryComesInPages(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	for range 103 {
		save(t, store, boolToggle("badge"))
	}
	changes, err := store.History(t.Context(), "badge", math.MaxInt64)
	if err != nil || len(changes) != 100 || changes[0].Revision != 103 || changes[99].Revision != 4 {
		t.Fatalf("first page has %d changes, error %v", len(changes), err)
	}
	if changes, err := store.History(t.Context(), "badge", changes[99].Revision); err != nil || len(changes) != 3 {
		t.Errorf("second page has %d changes, error %v, want 3", len(changes), err)
	}
}

func TestToggleAt(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	save(t, store, boolToggle("other"))
	first := save(t, store, boolToggle("badge"))
	save(t, store, boolToggle("other"))
	next := first
	next.Description = "New"
	second := save(t, store, next)

	err := store.Exclusive(t.Context(), func(tx toggle.Transaction) error {
		for revision, want := range map[int64]toggle.Toggle{2: first, 3: first, 4: second, 99: second} {
			if got, err := tx.ToggleAt(t.Context(), "badge", revision); err != nil || support.JSON(t, got) != support.JSON(t, want) {
				t.Errorf("at %d: %s, error %v, want %s", revision, support.JSON(t, got), err, support.JSON(t, want))
			}
		}
		if _, err := tx.ToggleAt(t.Context(), "badge", 1); !errors.Is(err, toggle.ErrNotFound) {
			t.Errorf("before it existed: error = %v, want ErrNotFound", err)
		}
		return nil
	})
	if err != nil {
		t.Error(err)
	}
}
