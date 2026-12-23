package account

import "context"

// Store is what the rules need from a database; package postgres provides it.
type Store interface {
	// Profile returns an empty profile for a user who has saved none.
	Profile(ctx context.Context, userID string) (Profile, error)
	SaveProfile(ctx context.Context, userID string, p Profile) error
}
