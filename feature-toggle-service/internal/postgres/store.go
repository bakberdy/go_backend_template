// Package postgres stores toggles in PostgreSQL. It implements toggle.Store, and
// its files have the topics of package toggle.
package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"feature-toggle-service/internal/toggle"
)

// Store implements toggle.Store.
type Store struct {
	pool *pgxpool.Pool
	// changing lets one change of this instance after the other reach the
	// database, so that those who wait don't take all its connections.
	changing chan struct{}
}

var _ toggle.Store = (*Store)(nil)

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool, changing: make(chan struct{}, 1)}
}

// transaction implements toggle.Transaction.
type transaction struct {
	pgx.Tx
	revision int64
}

func (t *transaction) Revision() int64 { return t.revision }

// Exclusive locks the row with the global revision until the end of change.
func (s *Store) Exclusive(ctx context.Context, change func(toggle.Transaction) error) error {
	select {
	case s.changing <- struct{}{}:
		defer func() { <-s.changing }()
	case <-ctx.Done():
		return ctx.Err()
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		t := &transaction{Tx: tx}
		if err := tx.QueryRow(ctx, `SELECT revision FROM global_revision FOR UPDATE`).Scan(&t.revision); err != nil {
			return fmt.Errorf("lock revision: %w", err)
		}
		return change(t)
	})
}
