package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"feature-toggle-service/internal/toggle"
)

// toggleColumns are the columns that scanToggle reads.
const toggleColumns = `name, category_key, description, type, allowed_values, min, max, "default", rules,
	owner, coalesce(to_char(remove_after, 'YYYY-MM-DD'), ''), archived, revision`

// querier runs queries inside or outside a transaction.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func (s *Store) Revision(ctx context.Context) (revision int64, err error) {
	err = s.pool.QueryRow(ctx, `SELECT revision FROM global_revision`).Scan(&revision)
	return revision, err
}

func (s *Store) ActiveToggles(ctx context.Context) (revision int64, toggles []toggle.Toggle, err error) {
	// Both queries of this transaction see the same moment.
	options := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err = pgx.BeginTxFunc(ctx, s.pool, options, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT revision FROM global_revision`).Scan(&revision); err != nil {
			return err
		}
		toggles, err = activeToggles(ctx, tx)
		return err
	})
	return revision, toggles, err
}

func (t *transaction) ActiveToggles(ctx context.Context) ([]toggle.Toggle, error) {
	return activeToggles(ctx, t)
}

func activeToggles(ctx context.Context, q querier) ([]toggle.Toggle, error) {
	rows, _ := q.Query(ctx, `SELECT `+toggleColumns+` FROM toggles WHERE NOT archived`)
	return pgx.CollectRows(rows, scanToggle)
}

func (s *Store) ListToggles(ctx context.Context, filter toggle.Filter) ([]toggle.Toggle, error) {
	rows, _ := s.pool.Query(ctx, `SELECT `+toggleColumns+` FROM toggles
		WHERE archived = $1
		  AND (category_key = $2 OR $2 = '')
		  AND (strpos(lower(name), lower($3)) > 0 OR strpos(lower(description), lower($3)) > 0)
		ORDER BY name`, filter.Archived, filter.Category, filter.Search)
	return pgx.CollectRows(rows, scanToggle)
}

func (s *Store) Toggle(ctx context.Context, name string) (toggle.Toggle, error) {
	return oneToggle(ctx, s.pool, name)
}

func (t *transaction) Toggle(ctx context.Context, name string) (toggle.Toggle, error) {
	return oneToggle(ctx, t, name)
}

func oneToggle(ctx context.Context, q querier, name string) (toggle.Toggle, error) {
	rows, _ := q.Query(ctx, `SELECT `+toggleColumns+` FROM toggles WHERE name = $1`, name)
	found, err := pgx.CollectExactlyOneRow(rows, scanToggle)
	if errors.Is(err, pgx.ErrNoRows) {
		return toggle.Toggle{}, toggle.ErrNotFound
	}
	return found, err
}

func (t *transaction) Save(ctx context.Context, before *toggle.Toggle, after toggle.Toggle, by toggle.Actor) (toggle.Toggle, error) {
	if err := t.QueryRow(ctx, `UPDATE global_revision SET revision = revision + 1 RETURNING revision`).Scan(&t.revision); err != nil {
		return toggle.Toggle{}, fmt.Errorf("raise revision: %w", err)
	}
	after.Revision = t.revision
	_, err := t.Exec(ctx, `INSERT INTO toggles (name, category_key, description, type, allowed_values, min, max,
			"default", rules, owner, remove_after, archived, revision)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, nullif($11, '')::date, $12, $13)
		ON CONFLICT (name) DO UPDATE SET (category_key, description, type, allowed_values, min, max,
			"default", rules, owner, remove_after, archived, revision) = (excluded.category_key,
			excluded.description, excluded.type, excluded.allowed_values, excluded.min, excluded.max,
			excluded."default", excluded.rules, excluded.owner, excluded.remove_after, excluded.archived,
			excluded.revision)`,
		after.Name, after.Category, after.Description, after.Type, after.AllowedValues, after.Min, after.Max,
		after.Default, after.Rules, after.Owner, after.RemoveAfter, after.Archived, after.Revision)
	if err != nil {
		return toggle.Toggle{}, fmt.Errorf("save toggle: %w", err)
	}
	return after, t.addChange(ctx, before, after, by)
}

func scanToggle(row pgx.CollectableRow) (t toggle.Toggle, err error) {
	err = row.Scan(&t.Name, &t.Category, &t.Description, &t.Type, &t.AllowedValues, &t.Min, &t.Max, &t.Default,
		&t.Rules, &t.Owner, &t.RemoveAfter, &t.Archived, &t.Revision)
	return t, err
}
