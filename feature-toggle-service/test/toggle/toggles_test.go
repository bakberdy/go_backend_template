package toggle_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"feature-toggle-service/internal/toggle"
	"feature-toggle-service/test/support"
)

var by = toggle.Actor{ID: "u-1", Name: "Test Person"}

func newService(store toggle.Store, groups toggle.GroupService) *toggle.Service {
	return toggle.NewService(store, groups, slog.New(slog.DiscardHandler))
}

// withGroups is a draft of a bool toggle with a rule for each group.
func withGroups(t *testing.T, name string, groups ...string) toggle.Draft {
	t.Helper()
	var rules []string
	for _, group := range groups {
		rules = append(rules, fmt.Sprintf(`{"when":{"groups":[%q]},"value":true}`, group))
	}
	return support.ParseJSON[toggle.Draft](t, fmt.Sprintf(
		`{"name":%q,"category":"seasonal","type":"bool","default":false,"rules":[%s],"owner":"mobile"}`, name, strings.Join(rules, ",")))
}

// must returns a toggle that was saved without an error.
func must(t *testing.T) func(toggle.Toggle, error) toggle.Toggle {
	return func(saved toggle.Toggle, err error) toggle.Toggle {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return saved
	}
}

func TestCreateGetAndList(t *testing.T) {
	service := newService(support.NewFakeStore(), &support.FakeGroups{})
	first := must(t)(service.Create(t.Context(), withGroups(t, "badge"), by))
	second := must(t)(service.Create(t.Context(), withGroups(t, "animation"), by))
	if first.Revision != 1 || second.Revision != 2 {
		t.Errorf("revisions %d and %d, want 1 and 2", first.Revision, second.Revision)
	}
	if got := must(t)(service.Get(t.Context(), "badge")); support.JSON(t, got) != support.JSON(t, first) {
		t.Errorf("toggle = %+v, want %+v", got, first)
	}
	if list, err := service.List(t.Context(), toggle.Filter{Category: "seasonal"}); err != nil || len(list) != 2 {
		t.Errorf("list = %v, error %v", list, err)
	}
	for _, filter := range []toggle.Filter{{Category: "a\x00"}, {Search: "\xff"}} {
		if list, err := service.List(t.Context(), filter); err != nil || len(list) != 0 {
			t.Errorf("list for %+v = %v, error %v", filter, list, err)
		}
	}
	for _, name := range []string{"unknown", "", "Bad Name", "a\x00"} {
		if _, err := service.Get(t.Context(), name); !errors.Is(err, toggle.ErrNotFound) {
			t.Errorf("%q: error = %v", name, err)
		}
	}
}

func TestNameIsTakenForever(t *testing.T) {
	service := newService(support.NewFakeStore(), &support.FakeGroups{})
	check := func(state string) {
		t.Helper()
		if _, err := service.Create(t.Context(), withGroups(t, "badge"), by); !errors.Is(err, toggle.ErrNameTaken) {
			t.Errorf("error for the name of an %s toggle = %v, want ErrNameTaken", state, err)
		}
	}
	must(t)(service.Create(t.Context(), withGroups(t, "badge"), by))
	check("active")
	must(t)(service.Archive(t.Context(), "badge", by))
	check("archived")
}

func TestUpdate(t *testing.T) {
	store := support.NewFakeStore()
	service := newService(store, &support.FakeGroups{})
	must(t)(service.Create(t.Context(), withGroups(t, "other"), by))
	created := must(t)(service.Create(t.Context(), withGroups(t, "badge"), by))
	must(t)(service.Create(t.Context(), withGroups(t, "one_more"), by))
	change := func(changes map[string]string) toggle.Draft {
		return support.ParseJSON[toggle.Draft](t, draft(t, "bool", changes))
	}

	for _, tt := range []struct {
		name    string
		changes map[string]string
		basedOn int64
		wrong   []string
	}{
		{"other name", map[string]string{"name": `"new_name"`}, 2, []string{"name"}},
		{"other type", map[string]string{"type": `"int"`, "default": `1`}, 2, []string{"type"}},
		{"text for a bool", map[string]string{"default": `"yes"`}, 2, []string{"default"}},
		{"no revision", nil, 0, []string{"based_on_revision"}},
		{"revision of the future", nil, 4, []string{"based_on_revision"}},
	} {
		if _, err := service.Update(t.Context(), "badge", change(tt.changes), tt.basedOn, by); !slices.Equal(wrongFields(err), tt.wrong) {
			t.Errorf("%s: wrong fields %v, want %v (error %v)", tt.name, wrongFields(err), tt.wrong, err)
		}
	}
	if got := must(t)(service.Get(t.Context(), "badge")); support.JSON(t, got) != support.JSON(t, created) {
		t.Errorf("a refused change left %+v", got)
	}
	if revision, _ := store.Revision(t.Context()); revision != 3 {
		t.Errorf("revision after refused changes = %d, want 3", revision)
	}

	// Name and type may be left out. Any revision since the last change will do.
	updated := must(t)(service.Update(t.Context(), "badge", change(map[string]string{"name": "", "type": "", "default": `true`}), 3, by))
	if updated.Name != "badge" || updated.Type != toggle.TypeBool || updated.Default != toggle.ValueOf(true) || updated.Revision != 4 {
		t.Errorf("updated = %+v", updated)
	}
	// The second of two people who loaded the same state loses.
	if _, err := service.Update(t.Context(), "badge", change(nil), 3, by); !errors.Is(err, toggle.ErrChanged) {
		t.Errorf("error = %v, want ErrChanged", err)
	}
	if got := must(t)(service.Get(t.Context(), "badge")); got.Default != toggle.ValueOf(true) {
		t.Errorf("the second change was saved: %+v", got)
	}
	for _, name := range []string{"unknown", "Bad Name"} {
		if _, err := service.Update(t.Context(), name, change(nil), 1, by); !errors.Is(err, toggle.ErrNotFound) {
			t.Errorf("%s: error = %v, want ErrNotFound", name, err)
		}
	}
}

func TestArchive(t *testing.T) {
	service := newService(support.NewFakeStore(), &support.FakeGroups{})
	must(t)(service.Create(t.Context(), withGroups(t, "badge"), by))
	if archived := must(t)(service.Archive(t.Context(), "badge", by)); !archived.Archived || archived.Revision != 2 {
		t.Errorf("archived = %+v", archived)
	}
	if active, err := service.List(t.Context(), toggle.Filter{}); err != nil || len(active) != 0 {
		t.Errorf("active toggles = %v, error %v", active, err)
	}
	if archived, err := service.List(t.Context(), toggle.Filter{Archived: true}); err != nil || len(archived) != 1 {
		t.Errorf("archived toggles = %v, error %v", archived, err)
	}
	if _, err := service.Archive(t.Context(), "badge", by); !errors.Is(err, toggle.ErrArchived) {
		t.Errorf("error = %v, want ErrArchived", err)
	}
	if _, err := service.Update(t.Context(), "badge", withGroups(t, "badge"), 2, by); !errors.Is(err, toggle.ErrArchived) {
		t.Errorf("error = %v, want ErrArchived", err)
	}
	if _, err := service.Archive(t.Context(), "unknown", by); !errors.Is(err, toggle.ErrNotFound) {
		t.Errorf("error = %v, want ErrNotFound", err)
	}
}

func TestChangeIsUsedAtOnce(t *testing.T) {
	service := newService(support.NewFakeStore(), &support.FakeGroups{})
	value := func() string {
		revision, values, err := service.Values(t.Context(), toggle.Query{Platform: "ios", AppVersion: "1"})
		return fmt.Sprint(revision, " ", support.JSON(t, values), " ", err)
	}
	must(t)(service.Create(t.Context(), withGroups(t, "badge"), by))
	if got := value(); got != `1 {"badge":false} <nil>` {
		t.Errorf("values after creating = %s", got)
	}
	must(t)(service.Archive(t.Context(), "badge", by))
	if got := value(); got != `2 {} <nil>` {
		t.Errorf("values after archiving = %s", got)
	}
}

// The user group service learns about a group before the toggle is saved, and
// that it isn't used any more after that.
func TestOrderOfAChange(t *testing.T) {
	store := support.NewFakeStore()
	groups := &support.FakeGroups{Groups: []string{"a", "b", "c"}}
	service := newService(store, groups)
	var revisions []string
	groups.Before = func(ctx context.Context, call string) error {
		revision, err := store.Revision(ctx)
		revisions = append(revisions, fmt.Sprint(call, " at ", revision))
		return err
	}
	check := func(step string, want ...string) {
		t.Helper()
		if !slices.Equal(revisions, want) {
			t.Errorf("%s: %q, want %q", step, revisions, want)
		}
		revisions = nil
	}

	must(t)(service.Create(t.Context(), withGroups(t, "badge", "a", "b"), by))
	check("create", "add badge at 0")
	groups.WantUses(t, `{"badge":["a","b"]}`)
	must(t)(service.Update(t.Context(), "badge", withGroups(t, "badge", "b", "c"), 1, by))
	check("exchange a group", "add badge at 1", "replace at 2")
	groups.WantUses(t, `{"badge":["b","c"]}`)
	must(t)(service.Update(t.Context(), "badge", withGroups(t, "badge", "c", "b"), 2, by))
	check("same groups")
	must(t)(service.Archive(t.Context(), "badge", by))
	check("archive", "replace at 4")
	groups.WantUses(t, `{}`)
	must(t)(service.Restore(t.Context(), "badge", 3, 4, by))
	check("restore", "add badge at 4")
	groups.WantUses(t, `{"badge":["b","c"]}`)
}

func TestChangeNeedsItsGroups(t *testing.T) {
	store := support.NewFakeStore()
	groups := &support.FakeGroups{Groups: []string{"a", "b"}}
	service := newService(store, groups)
	must(t)(service.Create(t.Context(), withGroups(t, "badge", "a"), by))

	// The error names the rule and the group.
	_, err := service.Update(t.Context(), "badge", withGroups(t, "badge", "a", "gone", "b"), 1, by)
	var validation *toggle.ValidationError
	if !errors.As(err, &validation) || len(validation.Fields) != 1 || !strings.Contains(validation.Fields["rules[1].when.groups"], "gone") {
		t.Errorf("error = %v, %+v", err, validation)
	}

	groups.Before = func(context.Context, string) error { return toggle.ErrGroupsUnavailable }
	if _, err := service.Update(t.Context(), "badge", withGroups(t, "badge", "b"), 1, by); !errors.Is(err, toggle.ErrGroupsUnavailable) {
		t.Errorf("error = %v, want ErrGroupsUnavailable", err)
	}
	if got := must(t)(service.Get(t.Context(), "badge")); got.Revision != 1 {
		t.Errorf("a refused change was saved: %+v", got)
	}

	// Without a new group the user group service isn't needed, so a feature can
	// always be switched off. The release is repeated later.
	must(t)(service.Update(t.Context(), "badge", withGroups(t, "badge"), 1, by))
	groups.WantUses(t, `{"badge":["a"]}`)
	groups.Before = nil
	if err := service.SendGroupUses(t.Context()); err != nil {
		t.Fatal(err)
	}
	groups.WantUses(t, `{}`)
}

func TestFailedSaveReleasesItsGroups(t *testing.T) {
	store := support.NewFakeStore()
	groups := &support.FakeGroups{Groups: []string{"a"}}
	service := newService(store, groups)
	broken := errors.New("connection lost")
	store.FailCommits(broken)
	groups.Before = func(_ context.Context, call string) error {
		if call == "replace" {
			store.FailCommits(nil)
		}
		return nil
	}
	if _, err := service.Create(t.Context(), withGroups(t, "badge", "a"), by); !errors.Is(err, broken) {
		t.Errorf("error = %v, want %v", err, broken)
	}
	groups.WantUses(t, `{}`)
}

func TestCallerWhoHasGoneChangesNothing(t *testing.T) {
	store := support.NewFakeStore()
	groups := &support.FakeGroups{Groups: []string{"a"}}
	service := newService(store, groups)
	must(t)(service.Create(t.Context(), withGroups(t, "badge", "a"), by))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	groups.Before = func(ctx context.Context, _ string) error { return ctx.Err() }
	must(t)(service.Archive(ctx, "badge", by))
	groups.WantUses(t, `{}`)
}

func TestDatabaseErrorsAreReturned(t *testing.T) {
	store := support.NewFakeStore()
	service := newService(store, &support.FakeGroups{})
	must(t)(service.Create(t.Context(), withGroups(t, "badge"), by))
	broken := errors.New("database is down")
	store.Fail(broken)
	for name, change := range map[string]func() (toggle.Toggle, error){
		"get":    func() (toggle.Toggle, error) { return service.Get(t.Context(), "badge") },
		"create": func() (toggle.Toggle, error) { return service.Create(t.Context(), withGroups(t, "new"), by) },
		"update": func() (toggle.Toggle, error) {
			return service.Update(t.Context(), "badge", withGroups(t, "badge"), 1, by)
		},
		"archive": func() (toggle.Toggle, error) { return service.Archive(t.Context(), "badge", by) },
		"restore": func() (toggle.Toggle, error) { return service.Restore(t.Context(), "badge", 1, 1, by) },
	} {
		if _, err := change(); !errors.Is(err, broken) {
			t.Errorf("%s: error = %v, want %v", name, err, broken)
		}
	}
}
