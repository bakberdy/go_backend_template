package toggle

import "context"

// Store is what the rules need from a database; package postgres provides it.
// Its methods return the errors of this package, such as ErrNotFound.
type Store interface {
	// Revision is the number of the last change of any toggle.
	Revision(ctx context.Context) (int64, error)
	// ActiveToggles returns every toggle that isn't archived, together with the
	// revision of the same moment.
	ActiveToggles(ctx context.Context) (revision int64, toggles []Toggle, err error)
	ListToggles(ctx context.Context, filter Filter) ([]Toggle, error)
	Toggle(ctx context.Context, name string) (Toggle, error)
	// History returns the changes before a revision, newest first and at most 100.
	History(ctx context.Context, name string, before int64) ([]Change, error)

	Categories(ctx context.Context) ([]Category, error)
	CreateCategory(ctx context.Context, c Category) (Category, error)
	UpdateCategory(ctx context.Context, c Category) (Category, error)
	// DeleteCategory returns ErrCategoryNotEmpty when the category has toggles.
	DeleteCategory(ctx context.Context, key string) error

	// Exclusive runs change while no other call of Exclusive runs, in this
	// instance or in another one. What it saves is kept if it returns nil.
	Exclusive(ctx context.Context, change func(Transaction) error) error
}

// Transaction is what a change may do with the database. It sees everything that
// earlier changes have saved.
type Transaction interface {
	Revision() int64
	Toggle(ctx context.Context, name string) (Toggle, error)
	// ToggleAt returns a toggle as it was at a revision, or ErrNotFound if it
	// didn't exist yet.
	ToggleAt(ctx context.Context, name string, revision int64) (Toggle, error)
	ActiveToggles(ctx context.Context) ([]Toggle, error)
	// HasCategory also keeps the category from being deleted meanwhile.
	HasCategory(ctx context.Context, key string) (bool, error)
	// Save raises the revision by one, saves the toggle with it and adds the
	// change to the history. before is nil for a new toggle.
	Save(ctx context.Context, before *Toggle, after Toggle, by Actor) (Toggle, error)
}
