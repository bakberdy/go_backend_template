package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"feature-toggle-service/internal/toggle"
)

// PostgreSQL error codes.
const (
	foreignKeyViolation = "23503"
	uniqueViolation     = "23505"
)

// categoryColumns are the columns that scanCategory reads.
const categoryColumns = `key, name, description, sort_order,
	(SELECT count(*) FROM toggles WHERE category_key = key AND NOT archived),
	(SELECT count(*) FROM toggles WHERE category_key = key AND archived)`

func (s *Store) Categories(ctx context.Context) ([]toggle.Category, error) {
	rows, _ := s.pool.Query(ctx, `SELECT `+categoryColumns+` FROM categories ORDER BY sort_order, key`)
	return pgx.CollectRows(rows, scanCategory)
}

func (s *Store) CreateCategory(ctx context.Context, c toggle.Category) (toggle.Category, error) {
	_, err := s.pool.Exec(ctx, `INSERT INTO categories (key, name, description, sort_order) VALUES ($1, $2, $3, $4)`,
		c.Key, c.Name, c.Description, c.SortOrder)
	if hasCode(err, uniqueViolation) {
		return toggle.Category{}, toggle.ErrKeyTaken
	}
	return c, err
}

func (s *Store) UpdateCategory(ctx context.Context, c toggle.Category) (toggle.Category, error) {
	rows, _ := s.pool.Query(ctx, `UPDATE categories SET name = $2, description = $3, sort_order = $4
		WHERE key = $1 RETURNING `+categoryColumns, c.Key, c.Name, c.Description, c.SortOrder)
	updated, err := pgx.CollectExactlyOneRow(rows, scanCategory)
	if errors.Is(err, pgx.ErrNoRows) {
		return toggle.Category{}, toggle.ErrCategoryNotFound
	}
	return updated, err
}

func (s *Store) DeleteCategory(ctx context.Context, key string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM categories WHERE key = $1`, key)
	if hasCode(err, foreignKeyViolation) {
		return toggle.ErrCategoryNotEmpty
	}
	if err == nil && tag.RowsAffected() == 0 {
		return toggle.ErrCategoryNotFound
	}
	return err
}

func (t *transaction) HasCategory(ctx context.Context, key string) (bool, error) {
	tag, err := t.Exec(ctx, `SELECT FROM categories WHERE key = $1 FOR KEY SHARE`, key)
	return tag.RowsAffected() == 1, err
}

func scanCategory(row pgx.CollectableRow) (c toggle.Category, err error) {
	err = row.Scan(&c.Key, &c.Name, &c.Description, &c.SortOrder, &c.Toggles, &c.ArchivedToggles)
	return c, err
}

func hasCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.SQLState() == code
}
