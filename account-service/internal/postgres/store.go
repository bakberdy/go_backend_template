// Package postgres stores accounts in PostgreSQL. It implements account.Store,
// and its files have the topics of package account.
package postgres

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"account-service/internal/account"
)

// Store implements account.Store.
type Store struct{ pool *pgxpool.Pool }

var _ account.Store = (*Store)(nil)

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }
