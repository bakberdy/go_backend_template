package group

import (
	"context"
	"io"
	"time"
)

// Store is what the rules need from a database; package postgres provides it.
// Its methods return the errors of this package, such as ErrNotFound. Every
// change saves its history entry in the same transaction.
type Store interface {
	ListGroups(ctx context.Context, archived bool, search string) ([]Group, error)
	Group(ctx context.Context, key string) (Group, error)
	CreateGroup(ctx context.Context, g Group, by Actor) (Group, error)
	UpdateGroup(ctx context.Context, g Group, by Actor) (Group, error)
	// ArchiveGroup returns an InUseError when the group has uses. It never
	// misses one that is added at the same moment.
	ArchiveGroup(ctx context.Context, key string, by Actor) (Group, error)

	// CreateImport saves a preview. ids holds one valid user ID per line.
	CreateImport(ctx context.Context, key string, mode Mode, ids io.Reader, by Actor) (Import, error)
	// ConfirmImport applies an import created after notBefore.
	ConfirmImport(ctx context.Context, key, id string, notBefore time.Time, by Actor) (Import, error)
	Imports(ctx context.Context, key string) ([]Import, error)
	DeletePendingImports(ctx context.Context, createdBefore time.Time) (int64, error)

	GroupsOfUser(ctx context.Context, userID string) ([]string, error)
	// MembersAfter returns up to limit members that sort after cursor.
	MembersAfter(ctx context.Context, key, cursor string, limit int) ([]string, error)
	// WriteMembers writes one consistent list, one user ID per line.
	WriteMembers(ctx context.Context, key string, w io.Writer, by Actor) error

	History(ctx context.Context, key string) ([]Event, error)

	// AddUses adds all of keys or, with an UnknownGroupsError, none.
	AddUses(ctx context.Context, service, item string, keys []string) error
	// ReplaceUses makes uses, groups by item, the only ones of service. It skips
	// and returns the groups that don't exist or are archived.
	ReplaceUses(ctx context.Context, service string, uses map[string][]string) (unknown []string, err error)
}
