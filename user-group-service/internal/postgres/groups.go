package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"user-group-service/internal/group"
)

const groupColumns = `key, name, description, archived, member_count, revision, created_at, updated_at`

func (s *Store) ListGroups(ctx context.Context, archived bool, search string) ([]group.Group, error) {
	rows, _ := s.pool.Query(ctx, `SELECT `+groupColumns+` FROM groups
		WHERE archived = $1
		  AND (strpos(lower(key), lower($2)) > 0 OR strpos(lower(name), lower($2)) > 0)
		ORDER BY key`, archived, search)
	return pgx.CollectRows(rows, scanGroup)
}

func (s *Store) Group(ctx context.Context, key string) (group.Group, error) {
	rows, _ := s.pool.Query(ctx, `SELECT `+groupColumns+` FROM groups WHERE key = $1`, key)
	return oneGroup(rows)
}

func (s *Store) CreateGroup(ctx context.Context, g group.Group, by group.Actor) (created group.Group, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		rows, _ := tx.Query(ctx, `INSERT INTO groups (key, name, description) VALUES ($1, $2, $3)
			RETURNING `+groupColumns, g.Key, g.Name, g.Description)
		if created, err = oneGroup(rows); err != nil {
			return err
		}
		return addEvent(ctx, tx, g.Key, group.ActionCreated, by)
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.SQLState() == "23505" { // unique_violation
		return group.Group{}, group.ErrKeyTaken
	}
	return created, err
}

func (s *Store) UpdateGroup(ctx context.Context, g group.Group, by group.Actor) (updated group.Group, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		rows, _ := tx.Query(ctx, `UPDATE groups SET name = $2, description = $3, updated_at = now()
			WHERE key = $1 AND NOT archived RETURNING `+groupColumns, g.Key, g.Name, g.Description)
		if updated, err = oneActiveGroup(rows); err != nil {
			return err
		}
		return addEvent(ctx, tx, g.Key, group.ActionUpdated, by)
	})
	return updated, err
}

func (s *Store) ArchiveGroup(ctx context.Context, key string, by group.Actor) (archived group.Group, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// AddUses locks the same row. The uses are read by a query of their own
		// after the lock, because only a new query sees what was saved while this
		// one waited.
		rows, _ := tx.Query(ctx, `SELECT `+groupColumns+` FROM groups WHERE key = $1 AND NOT archived FOR UPDATE`, key)
		if _, err := oneActiveGroup(rows); err != nil {
			return err
		}
		if uses, err := usesOf(ctx, tx, key); err != nil {
			return fmt.Errorf("read uses: %w", err)
		} else if len(uses) > 0 {
			return group.InUseError(uses)
		}
		rows, _ = tx.Query(ctx, `UPDATE groups SET archived = true, updated_at = now()
			WHERE key = $1 RETURNING `+groupColumns, key)
		if archived, err = oneGroup(rows); err != nil {
			return err
		}
		return addEvent(ctx, tx, key, group.ActionArchived, by)
	})
	return archived, err
}

func oneGroup(rows pgx.Rows) (group.Group, error) {
	g, err := pgx.CollectExactlyOneRow(rows, scanGroup)
	if errors.Is(err, pgx.ErrNoRows) {
		return group.Group{}, group.ErrNotFound
	}
	return g, err
}

// oneActiveGroup reads the result of a change that skips archived groups. The
// service has already checked that the group exists.
func oneActiveGroup(rows pgx.Rows) (group.Group, error) {
	g, err := oneGroup(rows)
	if errors.Is(err, group.ErrNotFound) {
		return group.Group{}, group.ErrArchived
	}
	return g, err
}

func scanGroup(row pgx.CollectableRow) (g group.Group, err error) {
	err = row.Scan(&g.Key, &g.Name, &g.Description, &g.Archived, &g.MemberCount, &g.Revision, &g.CreatedAt, &g.UpdatedAt)
	return g, err
}
