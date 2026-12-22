package toggle_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"feature-toggle-service/internal/toggle"
	"feature-toggle-service/test/support"
)

func TestSendGroupUses(t *testing.T) {
	store := support.NewFakeStore()
	groups := &support.FakeGroups{Groups: []string{"a", "b", "c"}}
	log := &support.Log{}
	service := toggle.NewService(store, groups, log.Logger())
	must(t)(service.Create(t.Context(), withGroups(t, "one", "b", "a", "b"), by))
	must(t)(service.Create(t.Context(), withGroups(t, "none"), by))
	must(t)(service.Create(t.Context(), withGroups(t, "archived", "c"), by))
	must(t)(service.Archive(t.Context(), "archived", by))

	// A lost message left another state behind.
	if _, err := groups.ReplaceUses(t.Context(), map[string][]string{"old": {"c"}}); err != nil {
		t.Fatal(err)
	}
	if err := service.SendGroupUses(t.Context()); err != nil {
		t.Fatal(err)
	}
	groups.WantUses(t, `{"one":["a","b"]}`)
	if log.String() != "" {
		t.Errorf("log = %s", log)
	}

	groups.Groups = []string{"b"}
	if err := service.SendGroupUses(t.Context()); err != nil || !strings.Contains(log.String(), `"groups":["a"]`) {
		t.Errorf("a missing group isn't in the log: %s, error %v", log, err)
	}
	broken := errors.New("no answer")
	groups.Before = func(context.Context, string) error { return broken }
	if err := service.SendGroupUses(t.Context()); !errors.Is(err, broken) {
		t.Errorf("error = %v, want %v", err, broken)
	}
	store.Fail(broken)
	if err := service.SendGroupUses(t.Context()); !errors.Is(err, broken) {
		t.Errorf("error = %v, want %v", err, broken)
	}
}

// The user group service refuses, but names no group of the toggle. That must
// not count as a yes.
func TestRefusalThatNamesNoGroup(t *testing.T) {
	groups := &support.FakeGroups{Groups: []string{"a"}}
	groups.Before = func(context.Context, string) error { return toggle.UnknownGroupsError{"other"} }
	service := newService(support.NewFakeStore(), groups)
	if _, err := service.Create(t.Context(), withGroups(t, "one", "a"), by); !errors.Is(err, toggle.ErrGroupsUnavailable) {
		t.Errorf("error = %v, want %v", err, toggle.ErrGroupsUnavailable)
	}
	if _, err := service.Get(t.Context(), "one"); !errors.Is(err, toggle.ErrNotFound) {
		t.Errorf("the toggle was saved, error = %v", err)
	}
}

// Complete lists and changes run at the same time. A list must never erase the
// groups of a change that it doesn't know yet.
func TestListsAndChangesAtOnce(t *testing.T) {
	groups := &support.FakeGroups{Groups: []string{"a", "b"}}
	service := newService(support.NewFakeStore(), groups)
	var wait sync.WaitGroup
	var want []string
	for i := range 20 {
		name := fmt.Sprintf("toggle_%02d", i)
		want = append(want, fmt.Sprintf(`%q:["b"]`, name))
		wait.Go(func() {
			if _, err := service.Create(t.Context(), withGroups(t, name, "a"), by); err != nil {
				t.Error(err)
				return
			}
			current, err := service.Get(t.Context(), name)
			if err != nil {
				t.Error(err)
				return
			}
			if _, err := service.Update(t.Context(), name, withGroups(t, name, "b"), current.Revision, by); err != nil {
				t.Error(err)
			}
		})
		wait.Go(func() {
			if err := service.SendGroupUses(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	wait.Wait()
	groups.WantUses(t, "{"+strings.Join(want, ",")+"}")
}
