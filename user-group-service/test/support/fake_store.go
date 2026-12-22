package support

import (
	"context"
	"io"
	"slices"
	"strings"
	"time"

	"user-group-service/internal/group"
)

// FakeStore is a group.Store without a database. It returns what a test puts in
// and remembers what it was given. It applies no rules of its own.
type FakeStore struct {
	Current   group.Group // the only group there is
	MemberIDs []string    // its members, sorted
	Err       error       // what ListGroups and WriteMembers return

	Saved     *group.Group        // what the last create or update was given
	Uploaded  *string             // the file that the last import was given
	NotBefore time.Time           // the age limit that the last confirmation or cleanup was given
	Uses      map[string][]string // what the last change of uses was given, as groups by item
}

var _ group.Store = (*FakeStore)(nil)

func (s *FakeStore) ListGroups(context.Context, bool, string) ([]group.Group, error) {
	return []group.Group{s.Current}, s.Err
}

func (s *FakeStore) Group(_ context.Context, key string) (group.Group, error) {
	if key != s.Current.Key {
		return group.Group{}, group.ErrNotFound
	}
	return s.Current, nil
}

func (s *FakeStore) CreateGroup(_ context.Context, g group.Group, _ group.Actor) (group.Group, error) {
	s.Saved = &g
	return g, nil
}

func (s *FakeStore) UpdateGroup(_ context.Context, g group.Group, _ group.Actor) (group.Group, error) {
	s.Saved = &g
	return g, nil
}

func (s *FakeStore) ArchiveGroup(context.Context, string, group.Actor) (group.Group, error) {
	return s.Current, nil
}

func (s *FakeStore) CreateImport(_ context.Context, key string, mode group.Mode, ids io.Reader, _ group.Actor) (group.Import, error) {
	data, err := io.ReadAll(ids)
	text := string(data)
	s.Uploaded = &text
	return group.Import{GroupKey: key, Mode: mode, Status: group.StatusPending}, err
}

func (s *FakeStore) ConfirmImport(_ context.Context, key, id string, notBefore time.Time, _ group.Actor) (group.Import, error) {
	s.NotBefore = notBefore
	return group.Import{ID: id, GroupKey: key, Status: group.StatusConfirmed}, nil
}

func (s *FakeStore) Imports(context.Context, string) ([]group.Import, error) { return nil, nil }

func (s *FakeStore) DeletePendingImports(_ context.Context, createdBefore time.Time) (int64, error) {
	s.NotBefore = createdBefore
	return 0, nil
}

func (s *FakeStore) GroupsOfUser(_ context.Context, userID string) ([]string, error) {
	if !slices.Contains(s.MemberIDs, userID) {
		return nil, nil
	}
	return []string{s.Current.Key}, nil
}

func (s *FakeStore) MembersAfter(_ context.Context, _, cursor string, limit int) ([]string, error) {
	first, found := slices.BinarySearch(s.MemberIDs, cursor)
	if found {
		first++
	}
	rest := s.MemberIDs[first:]
	return rest[:min(limit, len(rest))], nil
}

func (s *FakeStore) WriteMembers(_ context.Context, _ string, w io.Writer, _ group.Actor) error {
	if s.Err != nil {
		return s.Err
	}
	_, err := io.WriteString(w, strings.Join(append(s.MemberIDs, ""), "\n"))
	return err
}

func (s *FakeStore) History(context.Context, string) ([]group.Event, error) {
	return []group.Event{{Action: group.ActionCreated}}, nil
}

func (s *FakeStore) AddUses(_ context.Context, _, item string, keys []string) error {
	s.Uses = map[string][]string{item: keys}
	return nil
}

func (s *FakeStore) ReplaceUses(_ context.Context, _ string, uses map[string][]string) ([]string, error) {
	s.Uses = uses
	return nil, nil
}
