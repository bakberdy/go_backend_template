package group_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"user-group-service/internal/group"
	"user-group-service/test/support"
)

func TestAddUsesChecksFields(t *testing.T) {
	for _, tt := range []struct {
		name, item string
		groups     []string
		wrong      []string
	}{
		{name: "one group", item: "seasonal_badge", groups: []string{"testers"}},
		{name: "longest item, any characters", item: strings.Repeat("я", 127) + "/", groups: []string{"a", "b_2"}},
		{name: "nothing", wrong: []string{"groups", "item"}},
		{name: "too long item", item: strings.Repeat("я", 129), groups: []string{"a"}, wrong: []string{"item"}},
		{name: "item of spaces", item: " ", groups: []string{"a"}, wrong: []string{"item"}},
		{name: "item the database can't hold", item: "a\x00", groups: []string{"a"}, wrong: []string{"item"}},
		{name: "one wrong key", item: "a", groups: []string{"testers", "Beta Testers"}, wrong: []string{"groups"}},
		{name: "too long key", item: "a", groups: []string{strings.Repeat("k", 65)}, wrong: []string{"groups"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			store := &support.FakeStore{}
			err := group.NewService(store).AddUses(t.Context(), "toggles", tt.item, tt.groups)
			if wrong := wrongFields(err); !slices.Equal(wrong, tt.wrong) {
				t.Errorf("wrong fields = %v, want %v (error %v)", wrong, tt.wrong, err)
			}
			if tt.wrong == nil && !slices.Equal(store.Uses[tt.item], tt.groups) || tt.wrong != nil && store.Uses != nil {
				t.Errorf("saved %v", store.Uses)
			}
		})
	}
}

func TestReplaceUsesChecksFields(t *testing.T) {
	for _, tt := range []struct {
		name string
		uses map[string][]string
		ok   bool
	}{
		{"two items", map[string][]string{"a": {"testers"}, "b": {"testers", "beta"}}, true},
		{"nothing is used any more", map[string][]string{}, true},
		{"no list at all", nil, false},
		{"wrong item", map[string][]string{"": {"testers"}}, false},
		{"wrong key", map[string][]string{"a": {"testers", "Beta"}}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			store := &support.FakeStore{}
			_, err := group.NewService(store).ReplaceUses(t.Context(), "toggles", tt.uses)
			if wrong := wrongFields(err); (err == nil) != tt.ok || !tt.ok && !slices.Equal(wrong, []string{"uses"}) {
				t.Errorf("error = %v, wrong fields %v", err, wrong)
			}
			if saved := store.Uses != nil && maps.EqualFunc(store.Uses, tt.uses, slices.Equal); saved != tt.ok {
				t.Errorf("saved %v", store.Uses)
			}
		})
	}
}
