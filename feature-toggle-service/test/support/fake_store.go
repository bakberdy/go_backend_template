package support

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"sync"
	"testing"

	"feature-toggle-service/internal/toggle"
)

// FakeStore is a toggle.Store in memory. It applies no rules of its own.
type FakeStore struct {
	mu         sync.Mutex
	changing   sync.Mutex // held by Exclusive
	revision   int64
	toggles    map[string]toggle.Toggle
	history    []toggle.Change
	categories map[string]toggle.Category
	err        error // what every method returns, if set
	commitErr  error // what Exclusive returns instead of saving, if set
	loads      int
}

var _ toggle.Store = (*FakeStore)(nil)

// NewFakeStore returns a store with the category seasonal.
func NewFakeStore() *FakeStore {
	return &FakeStore{
		toggles:    map[string]toggle.Toggle{},
		categories: map[string]toggle.Category{"seasonal": {Key: "seasonal", Name: "Seasonal"}},
	}
}

// Fail makes every method return err from now on. Nil repairs the store.
func (s *FakeStore) Fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.err = err
}

// FailCommits makes every change fail at its very end.
func (s *FakeStore) FailCommits(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.commitErr = err
}

// Loads counts how often the active toggles were loaded.
func (s *FakeStore) Loads() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loads
}

func (s *FakeStore) Revision(context.Context) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.revision, s.err
}

func (s *FakeStore) ActiveToggles(context.Context) (int64, []toggle.Toggle, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loads++
	return s.revision, s.list(func(t toggle.Toggle) bool { return !t.Archived }), s.err
}

func (s *FakeStore) ListToggles(_ context.Context, filter toggle.Filter) ([]toggle.Toggle, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.list(func(t toggle.Toggle) bool {
		return t.Archived == filter.Archived && (filter.Category == "" || t.Category == filter.Category)
	}), s.err
}

func (s *FakeStore) list(chosen func(toggle.Toggle) bool) (toggles []toggle.Toggle) {
	for _, name := range slices.Sorted(maps.Keys(s.toggles)) {
		if t := s.toggles[name]; chosen(t) {
			toggles = append(toggles, t)
		}
	}
	return toggles
}

func (s *FakeStore) Toggle(_ context.Context, name string) (toggle.Toggle, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, found := s.toggles[name]
	if s.err == nil && !found {
		return toggle.Toggle{}, toggle.ErrNotFound
	}
	return t, s.err
}

func (s *FakeStore) History(_ context.Context, name string, before int64) (changes []toggle.Change, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, change := range slices.Backward(s.history) {
		if change.After.Name == name && change.Revision < before {
			changes = append(changes, change)
		}
	}
	return changes, s.err
}

func (s *FakeStore) Categories(context.Context) ([]toggle.Category, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.SortedFunc(maps.Values(s.categories), func(a, b toggle.Category) int {
		return cmp.Or(cmp.Compare(a.SortOrder, b.SortOrder), cmp.Compare(a.Key, b.Key))
	}), s.err
}

func (s *FakeStore) CreateCategory(_ context.Context, c toggle.Category) (toggle.Category, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, found := s.categories[c.Key]; found {
		return toggle.Category{}, toggle.ErrKeyTaken
	}
	s.categories[c.Key] = c
	return c, s.err
}

func (s *FakeStore) UpdateCategory(_ context.Context, c toggle.Category) (toggle.Category, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, found := s.categories[c.Key]; !found {
		return toggle.Category{}, toggle.ErrCategoryNotFound
	}
	s.categories[c.Key] = c
	return c, s.err
}

func (s *FakeStore) DeleteCategory(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, found := s.categories[key]; !found {
		return toggle.ErrCategoryNotFound
	}
	delete(s.categories, key)
	return s.err
}

func (s *FakeStore) Exclusive(_ context.Context, change func(toggle.Transaction) error) error {
	s.changing.Lock()
	defer s.changing.Unlock()
	s.mu.Lock()
	revision, toggles, history, err := s.revision, maps.Clone(s.toggles), slices.Clone(s.history), s.err
	s.mu.Unlock()
	if err != nil {
		return err
	}
	err = change(fakeTransaction{s})

	s.mu.Lock()
	defer s.mu.Unlock()
	if err = cmp.Or(err, s.commitErr); err != nil {
		s.revision, s.toggles, s.history = revision, toggles, history
	}
	return err
}

// fakeTransaction changes the store at once. Exclusive takes it back when the
// change fails.
type fakeTransaction struct{ *FakeStore }

func (s fakeTransaction) Revision() int64 {
	revision, _ := s.FakeStore.Revision(context.Background())
	return revision
}

func (s fakeTransaction) ActiveToggles(ctx context.Context) ([]toggle.Toggle, error) {
	_, toggles, err := s.FakeStore.ActiveToggles(ctx)
	return toggles, err
}

func (s fakeTransaction) ToggleAt(ctx context.Context, name string, revision int64) (toggle.Toggle, error) {
	changes, err := s.History(ctx, name, revision+1)
	if err == nil && len(changes) == 0 {
		return toggle.Toggle{}, toggle.ErrNotFound
	}
	return changes[0].After, err
}

func (s fakeTransaction) HasCategory(_ context.Context, key string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, found := s.categories[key]
	return found, s.err
}

func (s fakeTransaction) Save(_ context.Context, before *toggle.Toggle, after toggle.Toggle, by toggle.Actor) (toggle.Toggle, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.revision++
	after.Revision = s.revision
	s.toggles[after.Name] = after
	s.history = append(s.history, toggle.Change{Revision: s.revision, Before: before, After: after, By: by})
	return after, s.err
}

// FakeGroups is a toggle.GroupService in memory. A test may set its fields
// before it uses them.
type FakeGroups struct {
	Groups  []string            // all active groups
	Members map[string][]string // the groups of each user
	// Before runs at the start of every call, if set. Its error is the answer.
	Before func(ctx context.Context, call string) error

	mu    sync.Mutex
	uses  map[string][]string
	calls []string
}

var _ toggle.GroupService = (*FakeGroups)(nil)

// Calls returns what was called so far, such as "groups of u-1".
func (g *FakeGroups) Calls() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.calls)
}

// WantUses checks the protected groups, which are JSON by toggle.
func (g *FakeGroups) WantUses(t *testing.T, want string) {
	t.Helper()
	g.mu.Lock()
	defer g.mu.Unlock()
	if got := JSON(t, g.uses); got != want {
		t.Errorf("protected groups = %s, want %s", got, want)
	}
}

func (g *FakeGroups) called(ctx context.Context, call string) error {
	g.mu.Lock()
	g.calls = append(g.calls, call)
	g.mu.Unlock()
	if g.Before == nil {
		return nil
	}
	return g.Before(ctx, call)
}

func (g *FakeGroups) GroupsOfUser(ctx context.Context, userID string) ([]string, error) {
	if err := g.called(ctx, "groups of "+userID); err != nil {
		return nil, err
	}
	return g.Members[userID], nil
}

func (g *FakeGroups) AddUses(ctx context.Context, name string, groups []string) error {
	if err := g.called(ctx, "add "+name); err != nil {
		return err
	}
	if _, unknown := g.known(groups); len(unknown) > 0 {
		return toggle.UnknownGroupsError(unknown)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.uses == nil {
		g.uses = map[string][]string{}
	}
	g.uses[name] = slices.Compact(slices.Sorted(slices.Values(append(groups, g.uses[name]...))))
	return nil
}

func (g *FakeGroups) ReplaceUses(ctx context.Context, uses map[string][]string) (unknown []string, err error) {
	if err := g.called(ctx, "replace"); err != nil {
		return nil, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.uses = map[string][]string{}
	for name, groups := range uses {
		right, wrong := g.known(groups)
		g.uses[name], unknown = right, append(unknown, wrong...)
	}
	return unknown, nil
}

func (g *FakeGroups) known(groups []string) (known, unknown []string) {
	for _, group := range groups {
		if slices.Contains(g.Groups, group) {
			known = append(known, group)
		} else {
			unknown = append(unknown, group)
		}
	}
	return known, unknown
}
