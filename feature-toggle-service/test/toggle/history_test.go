package toggle_test

import (
	"errors"
	"slices"
	"testing"

	"feature-toggle-service/internal/toggle"
	"feature-toggle-service/test/support"
)

func TestHistoryAndRestore(t *testing.T) {
	store := support.NewFakeStore()
	service := newService(store, &support.FakeGroups{Groups: []string{"a"}})
	must(t)(service.Create(t.Context(), withGroups(t, "other"), by))
	must(t)(service.Create(t.Context(), withGroups(t, "badge", "a"), by))              // 2
	must(t)(service.Archive(t.Context(), "other", by))                                 // 3
	must(t)(service.Update(t.Context(), "badge", withGroups(t, "badge"), 3, by))       // 4
	must(t)(service.Archive(t.Context(), "badge", toggle.Actor{ID: "u-2", Name: "B"})) // 5

	revisions := func() (all []int64) {
		t.Helper()
		changes, err := service.History(t.Context(), "badge", 0)
		if err != nil {
			t.Fatal(err)
		}
		for i, change := range changes {
			all = append(all, change.Revision)
			first := i == len(changes)-1
			if first != (change.Before == nil) || !first && support.JSON(t, change.Before) != support.JSON(t, changes[i+1].After) {
				t.Errorf("change %d: before %+v", change.Revision, change.Before)
			}
		}
		return all
	}
	if got := revisions(); !slices.Equal(got, []int64{5, 4, 2}) {
		t.Errorf("history = %v, want 5, 4 and 2", got)
	}
	if changes, err := service.History(t.Context(), "badge", 5); err != nil || len(changes) != 2 || changes[0].By != by {
		t.Errorf("history before 5 = %+v, error %v", changes, err)
	}

	// The state at revision 3 is the one that change 2 saved.
	restored := must(t)(service.Restore(t.Context(), "badge", 3, 5, by))
	if restored.Archived || len(restored.Rules) != 1 || restored.Revision != 6 {
		t.Errorf("restored = %+v", restored)
	}
	if got := revisions(); !slices.Equal(got, []int64{6, 5, 4, 2}) {
		t.Errorf("history after restoring = %v", got)
	}

	for _, tt := range []struct {
		name              string
		revision, basedOn int64
		wrong             []string
		err               error
	}{
		{"before the toggle existed", 1, 6, []string{"revision"}, nil},
		{"the current state", 6, 6, []string{"revision"}, nil},
		{"a revision of the future", 7, 6, []string{"revision"}, nil},
		{"no revision", 0, 6, []string{"revision"}, nil},
		{"based on an older state", 2, 5, nil, toggle.ErrChanged},
		{"based on nothing", 2, 0, []string{"based_on_revision"}, nil},
	} {
		_, err := service.Restore(t.Context(), "badge", tt.revision, tt.basedOn, by)
		if !slices.Equal(wrongFields(err), tt.wrong) || tt.err != nil && !errors.Is(err, tt.err) {
			t.Errorf("%s: error = %v, wrong fields %v", tt.name, err, wrongFields(err))
		}
	}
	for _, name := range []string{"unknown", "Bad Name"} {
		_, historyErr := service.History(t.Context(), name, 0)
		_, restoreErr := service.Restore(t.Context(), name, 1, 1, by)
		if !errors.Is(historyErr, toggle.ErrNotFound) || !errors.Is(restoreErr, toggle.ErrNotFound) {
			t.Errorf("%s: errors %v and %v, want ErrNotFound", name, historyErr, restoreErr)
		}
	}
}

// Old states may need what is gone by now.
func TestRestoreChecksGroupsAndCategory(t *testing.T) {
	store := support.NewFakeStore()
	groups := &support.FakeGroups{Groups: []string{"a"}}
	service := newService(store, groups)
	must(t)(service.Create(t.Context(), withGroups(t, "badge", "a"), by))
	must(t)(service.Update(t.Context(), "badge", withGroups(t, "badge"), 1, by))

	groups.Groups = nil // archived meanwhile
	if _, err := service.Restore(t.Context(), "badge", 1, 2, by); !slices.Equal(wrongFields(err), []string{"rules[0].when.groups"}) {
		t.Errorf("error = %v, wrong fields %v", err, wrongFields(err))
	}
	if err := store.DeleteCategory(t.Context(), "seasonal"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Restore(t.Context(), "badge", 1, 2, by); !slices.Equal(wrongFields(err), []string{"category"}) {
		t.Errorf("error = %v, wrong fields %v", err, wrongFields(err))
	}
}
