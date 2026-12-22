package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"feature-toggle-service/internal/toggle"
)

// historyPage is how many changes are returned at most.
const historyPage = 100

func (s *Store) History(ctx context.Context, name string, before int64) ([]toggle.Change, error) {
	rows, _ := s.pool.Query(ctx, `SELECT revision, before, after, changed_by_id, changed_by_name, changed_at
		FROM toggle_history WHERE toggle_name = $1 AND revision < $2
		ORDER BY revision DESC LIMIT $3`, name, before, historyPage)
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (c toggle.Change, err error) {
		err = row.Scan(&c.Revision, &c.Before, &c.After, &c.By.ID, &c.By.Name, &c.At)
		return c, err
	})
}

func (t *transaction) ToggleAt(ctx context.Context, name string, revision int64) (earlier toggle.Toggle, err error) {
	err = t.QueryRow(ctx, `SELECT after FROM toggle_history WHERE toggle_name = $1 AND revision <= $2
		ORDER BY revision DESC LIMIT 1`, name, revision).Scan(&earlier)
	if errors.Is(err, pgx.ErrNoRows) {
		return toggle.Toggle{}, toggle.ErrNotFound
	}
	return earlier, err
}

func (t *transaction) addChange(ctx context.Context, before *toggle.Toggle, after toggle.Toggle, by toggle.Actor) error {
	_, err := t.Exec(ctx, `INSERT INTO toggle_history (revision, toggle_name, before, after, changed_by_id, changed_by_name)
		VALUES ($1, $2, $3, $4, $5, $6)`, after.Revision, after.Name, before, after, by.ID, by.Name)
	if err != nil {
		return fmt.Errorf("save history: %w", err)
	}
	return nil
}
