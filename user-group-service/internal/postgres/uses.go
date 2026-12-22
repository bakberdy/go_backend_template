package postgres

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"user-group-service/internal/group"
)

func (s *Store) AddUses(ctx context.Context, service, item string, keys []string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		unknown, err := addUses(ctx, tx, service, map[string][]string{item: keys})
		if err == nil && len(unknown) > 0 {
			return group.UnknownGroupsError(unknown)
		}
		return err
	})
}

func (s *Store) ReplaceUses(ctx context.Context, service string, uses map[string][]string) (unknown []string, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if unknown, err = addUses(ctx, tx, service, uses); err != nil {
			return err
		}
		items, keys := pairs(uses)
		if _, err := tx.Exec(ctx, `DELETE FROM group_uses WHERE service = $1 AND (item, group_key) NOT IN (
			SELECT * FROM unnest($2::text[], $3::text[]))`, service, items, keys); err != nil {
			return fmt.Errorf("release groups: %w", err)
		}
		return nil
	})
	return unknown, err
}

// addUses adds the uses of all groups that can be used and returns the keys of
// the others.
func addUses(ctx context.Context, tx pgx.Tx, service string, uses map[string][]string) (unknown []string, err error) {
	// The requests of one service wait for each other, so what the later one
	// says is what stays.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "group_uses "+service); err != nil {
		return nil, fmt.Errorf("lock uses: %w", err)
	}
	items, keys := pairs(uses)

	// ArchiveGroup locks the same rows, so a group can't be archived between this
	// check and the end of the transaction. This lock doesn't wait for imports.
	rows, _ := tx.Query(ctx, `SELECT key FROM groups WHERE key = ANY($1) AND NOT archived
		ORDER BY key FOR KEY SHARE`, keys)
	known, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("lock groups: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO group_uses (service, item, group_key)
		SELECT $1, item, group_key FROM unnest($2::text[], $3::text[]) AS used (item, group_key)
		WHERE group_key = ANY($4) ON CONFLICT DO NOTHING`, service, items, keys, known); err != nil {
		return nil, fmt.Errorf("save uses: %w", err)
	}

	for _, key := range keys {
		if !slices.Contains(known, key) && !slices.Contains(unknown, key) {
			unknown = append(unknown, key)
		}
	}
	slices.Sort(unknown)
	return unknown, nil
}

// pairs returns uses as two columns: each item next to each of its groups.
func pairs(uses map[string][]string) (items, keys []string) {
	items, keys = []string{}, []string{} // PostgreSQL takes nil for NULL
	for item, groups := range uses {
		for _, key := range groups {
			items, keys = append(items, item), append(keys, key)
		}
	}
	return items, keys
}

// usesOf returns up to listLimit uses of a group.
func usesOf(ctx context.Context, tx pgx.Tx, key string) ([]group.Use, error) {
	rows, _ := tx.Query(ctx, `SELECT service, item FROM group_uses WHERE group_key = $1
		ORDER BY service, item LIMIT $2`, key, listLimit)
	return pgx.CollectRows(rows, pgx.RowToStructByPos[group.Use])
}
