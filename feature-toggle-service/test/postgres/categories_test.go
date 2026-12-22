package postgres_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"feature-toggle-service/internal/toggle"
)

func TestCategories(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	if _, err := store.CreateCategory(t.Context(), toggle.Category{Key: "seasonal", Name: "Again"}); !errors.Is(err, toggle.ErrKeyTaken) {
		t.Errorf("error = %v, want ErrKeyTaken", err)
	}
	for _, name := range []string{"a", "b", "c"} {
		next := boolToggle(name)
		next.Archived = name == "c"
		save(t, store, next)
	}
	want := toggle.Category{Key: "seasonal", Name: "Season", Description: "Winter", SortOrder: 5, Toggles: 2, ArchivedToggles: 1}
	updated, err := store.UpdateCategory(t.Context(), toggle.Category{Key: "seasonal", Name: "Season", Description: "Winter", SortOrder: 5})
	if err != nil || updated != want {
		t.Errorf("updated = %+v, error %v, want %+v", updated, err, want)
	}
	all, err := store.Categories(t.Context())
	if err != nil || !reflect.DeepEqual(all, []toggle.Category{{Key: "payments", Name: "payments"}, want}) {
		t.Errorf("categories = %+v, error %v", all, err)
	}
	if _, err := store.UpdateCategory(t.Context(), toggle.Category{Key: "unknown", Name: "X"}); !errors.Is(err, toggle.ErrCategoryNotFound) {
		t.Errorf("error = %v, want ErrCategoryNotFound", err)
	}
}

func TestDeleteCategory(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	next := boolToggle("old")
	next.Archived = true
	save(t, store, next)
	for key, want := range map[string]error{"seasonal": toggle.ErrCategoryNotEmpty, "payments": nil, "unknown": toggle.ErrCategoryNotFound} {
		if err := store.DeleteCategory(t.Context(), key); !errors.Is(err, want) {
			t.Errorf("delete %s: error = %v, want %v", key, err, want)
		}
	}
	if all, err := store.Categories(t.Context()); err != nil || len(all) != 1 {
		t.Errorf("categories = %+v, error %v", all, err)
	}
}

// A category that a change has found stays until the change is saved.
func TestCategoryIsNotDeletedDuringAChange(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	deleted := make(chan error, 1)
	err := store.Exclusive(t.Context(), func(tx toggle.Transaction) error {
		if found, err := tx.HasCategory(t.Context(), "unknown"); err != nil || found {
			t.Errorf("unknown category: found %v, error %v", found, err)
		}
		if found, err := tx.HasCategory(t.Context(), "seasonal"); err != nil || !found {
			t.Errorf("category: found %v, error %v", found, err)
		}
		go func() { deleted <- store.DeleteCategory(t.Context(), "seasonal") }()
		select {
		case err := <-deleted:
			t.Errorf("deleting didn't wait for the change, error %v", err)
		case <-time.After(200 * time.Millisecond):
		}
		_, err := tx.Save(t.Context(), nil, boolToggle("badge"), by)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-deleted; !errors.Is(err, toggle.ErrCategoryNotEmpty) {
		t.Errorf("error = %v, want ErrCategoryNotEmpty", err)
	}
}
