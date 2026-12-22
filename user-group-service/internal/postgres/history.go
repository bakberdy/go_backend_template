package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"user-group-service/internal/group"
)

func (s *Store) History(ctx context.Context, key string) ([]group.Event, error) {
	rows, _ := s.pool.Query(ctx, `SELECT action, actor_id, actor_name, created_at FROM group_events
		WHERE group_key = $1 ORDER BY id DESC LIMIT $2`, key, listLimit)
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (e group.Event, err error) {
		err = row.Scan(&e.Action, &e.Actor.ID, &e.Actor.Name, &e.CreatedAt)
		return e, err
	})
}

func addEvent(ctx context.Context, tx pgx.Tx, key string, action group.Action, by group.Actor) error {
	_, err := tx.Exec(ctx, `INSERT INTO group_events (group_key, action, actor_id, actor_name)
		VALUES ($1, $2, $3, $4)`, key, action, by.ID, by.Name)
	if err != nil {
		return fmt.Errorf("save history: %w", err)
	}
	return nil
}
