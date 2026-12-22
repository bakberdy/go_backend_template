package toggle

import "context"

const maxSortOrder = 1_000_000

// Category puts toggles in order for the people who manage them. Apps never see
// it.
type Category struct {
	Key         string
	Name        string
	Description string
	SortOrder   int
	// Toggles and ArchivedToggles count the toggles in the category.
	Toggles         int
	ArchivedToggles int
}

// Categories returns all categories by their sort order.
func (s *Service) Categories(ctx context.Context) ([]Category, error) {
	return s.store.Categories(ctx)
}

func (s *Service) CreateCategory(ctx context.Context, c Category) (Category, error) {
	problems := c.check()
	if !validKey(c.Key) {
		problems["key"] = keyProblem
	}
	if len(problems) > 0 {
		return Category{}, &ValidationError{categoryProblem, problems}
	}
	return s.store.CreateCategory(ctx, c)
}

// UpdateCategory changes everything but the key.
func (s *Service) UpdateCategory(ctx context.Context, c Category) (Category, error) {
	if !validKey(c.Key) {
		return Category{}, ErrCategoryNotFound
	}
	if problems := c.check(); len(problems) > 0 {
		return Category{}, &ValidationError{categoryProblem, problems}
	}
	return s.store.UpdateCategory(ctx, c)
}

// DeleteCategory deletes a category without toggles. Archived ones count too.
func (s *Service) DeleteCategory(ctx context.Context, key string) error {
	if !validKey(key) {
		return ErrCategoryNotFound
	}
	return s.store.DeleteCategory(ctx, key)
}

const categoryProblem = "The category can't be saved."

// check returns what is wrong with a category, apart from its key.
func (c Category) check() map[string]string {
	problems := map[string]string{}
	if !validName(c.Name) {
		problems["name"] = nameProblem
	}
	if !validText(c.Description, maxDescriptionLength) {
		problems["description"] = "Must have at most 1000 characters."
	}
	if c.SortOrder < 0 || c.SortOrder > maxSortOrder {
		problems["sort_order"] = "Must be from 0 to 1000000."
	}
	return problems
}
