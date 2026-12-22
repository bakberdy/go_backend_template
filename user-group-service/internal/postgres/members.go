package postgres

import (
	"bufio"
	"context"
	"fmt"
	"io"

	"github.com/jackc/pgx/v5"

	"user-group-service/internal/group"
)

func (s *Store) GroupsOfUser(ctx context.Context, userID string) ([]string, error) {
	rows, _ := s.pool.Query(ctx, `SELECT m.group_key FROM group_members m
		JOIN groups g ON g.key = m.group_key
		WHERE m.user_id = $1 AND NOT g.archived ORDER BY m.group_key`, userID)
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (s *Store) MembersAfter(ctx context.Context, key, cursor string, limit int) ([]string, error) {
	rows, _ := s.pool.Query(ctx, `SELECT user_id FROM group_members
		WHERE group_key = $1 AND user_id > $2 ORDER BY user_id LIMIT $3`, key, cursor, limit)
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (s *Store) WriteMembers(ctx context.Context, key string, w io.Writer, by group.Actor) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := addEvent(ctx, tx, key, group.ActionMembersDownloaded, by); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT user_id FROM group_members WHERE group_key = $1 ORDER BY user_id`, key)
		if err != nil {
			return err
		}
		out := bufio.NewWriter(w)
		var id string
		if _, err := pgx.ForEachRow(rows, []any{&id}, func() error {
			_, err := out.WriteString(id + "\n")
			return err
		}); err != nil {
			return fmt.Errorf("read members: %w", err)
		}
		return out.Flush()
	})
}
