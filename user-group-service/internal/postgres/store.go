// Package postgres stores groups in PostgreSQL. It implements group.Store, and
// its files have the topics of package group.
package postgres

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"user-group-service/internal/group"
)

// listLimit is how many imports or events of a group are returned at most.
const listLimit = 100

// Store implements group.Store.
type Store struct{ pool *pgxpool.Pool }

var _ group.Store = (*Store)(nil)

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }
