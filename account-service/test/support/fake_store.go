package support

import (
	"context"

	"account-service/internal/account"
)

// FakeStore is an account.Store without a database. It applies no rules of its
// own.
type FakeStore struct {
	Profiles map[string]account.Profile // by user ID
	Err      error                      // what every method returns
	Limited  bool                       // whether the last call had a time limit
}

var _ account.Store = (*FakeStore)(nil)

func (s *FakeStore) Profile(ctx context.Context, userID string) (account.Profile, error) {
	_, s.Limited = ctx.Deadline()
	return s.Profiles[userID], s.Err
}

func (s *FakeStore) SaveProfile(ctx context.Context, userID string, p account.Profile) error {
	_, s.Limited = ctx.Deadline()
	if s.Err != nil {
		return s.Err
	}
	if s.Profiles == nil {
		s.Profiles = map[string]account.Profile{}
	}
	s.Profiles[userID] = p
	return nil
}
