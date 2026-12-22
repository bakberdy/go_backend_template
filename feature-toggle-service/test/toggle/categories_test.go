package toggle_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"feature-toggle-service/internal/toggle"
	"feature-toggle-service/test/support"
)

func TestCategories(t *testing.T) {
	service := newService(support.NewFakeStore(), &support.FakeGroups{})
	created, err := service.CreateCategory(t.Context(), toggle.Category{Key: "payments", Name: "Payments", SortOrder: 1})
	if err != nil || created.Key != "payments" {
		t.Errorf("created = %+v, error %v", created, err)
	}
	if _, err := service.UpdateCategory(t.Context(), toggle.Category{Key: "seasonal", Name: "Season", SortOrder: 2}); err != nil {
		t.Error(err)
	}
	all, err := service.Categories(t.Context())
	if err != nil || len(all) != 2 || all[0].Key != "payments" || all[1].Name != "Season" {
		t.Errorf("categories = %+v, error %v", all, err)
	}
	if err := service.DeleteCategory(t.Context(), "payments"); err != nil {
		t.Error(err)
	}
	for _, key := range []string{"payments", "Bad Key", "a\x00"} {
		_, updateErr := service.UpdateCategory(t.Context(), toggle.Category{Key: key, Name: "X"})
		if err := service.DeleteCategory(t.Context(), key); !errors.Is(err, toggle.ErrCategoryNotFound) || !errors.Is(updateErr, toggle.ErrCategoryNotFound) {
			t.Errorf("%q: errors %v and %v, want ErrCategoryNotFound", key, err, updateErr)
		}
	}
}

func TestCategoryFields(t *testing.T) {
	right := toggle.Category{Key: "payments", Name: "Payments"}
	for _, tt := range []struct {
		name   string
		change func(*toggle.Category)
		wrong  []string
	}{
		{"right", func(*toggle.Category) {}, nil},
		{"longest", func(c *toggle.Category) {
			c.Key, c.Name, c.Description, c.SortOrder = strings.Repeat("k", 64), strings.Repeat("é", 100), strings.Repeat("é", 1000), 1_000_000
		}, nil},
		{"empty", func(c *toggle.Category) { *c = toggle.Category{} }, []string{"key", "name"}},
		{"too long", func(c *toggle.Category) {
			c.Key, c.Name, c.Description, c.SortOrder = strings.Repeat("k", 65), strings.Repeat("é", 101), strings.Repeat("é", 1001), 1_000_001
		}, []string{"description", "key", "name", "sort_order"}},
		{"below 0", func(c *toggle.Category) { c.SortOrder = -1 }, []string{"sort_order"}},
	} {
		service := newService(support.NewFakeStore(), &support.FakeGroups{})
		category := right
		tt.change(&category)
		if _, err := service.CreateCategory(t.Context(), category); !slices.Equal(wrongFields(err), tt.wrong) {
			t.Errorf("create %s: wrong fields %v, want %v", tt.name, wrongFields(err), tt.wrong)
		}
		category.Key = "seasonal"
		wrong := slices.DeleteFunc(slices.Clone(tt.wrong), func(field string) bool { return field == "key" })
		if _, err := service.UpdateCategory(t.Context(), category); !slices.Equal(wrongFields(err), wrong) {
			t.Errorf("update %s: wrong fields %v, want %v", tt.name, wrongFields(err), wrong)
		}
	}
}
