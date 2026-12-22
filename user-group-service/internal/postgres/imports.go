package postgres

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/jackc/pgx/v5"

	"user-group-service/internal/group"
)

const importColumns = `id::text, group_key, mode, status, based_on_revision, file_ids, added, removed,
	unchanged, created_by_id, created_by_name, created_at, confirmed_at`

func (s *Store) CreateImport(ctx context.Context, key string, mode group.Mode, ids io.Reader, by group.Actor) (imp group.Import, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `CREATE TEMP TABLE upload (user_id text COLLATE "C" NOT NULL) ON COMMIT DROP`); err != nil {
			return fmt.Errorf("create upload table: %w", err)
		}
		lines := bufio.NewScanner(ids)
		source := pgx.CopyFromFunc(func() ([]any, error) {
			if !lines.Scan() {
				return nil, lines.Err()
			}
			return []any{lines.Text()}, nil
		})
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"upload"}, []string{"user_id"}, source); err != nil {
			return fmt.Errorf("copy user IDs: %w", err)
		}
		if _, err := tx.Exec(ctx, `ANALYZE upload`); err != nil {
			return fmt.Errorf("analyze upload: %w", err)
		}

		// The lock keeps the members still while the preview is counted.
		var revision int64
		var members int
		err := tx.QueryRow(ctx, `SELECT revision, member_count FROM groups
			WHERE key = $1 AND NOT archived FOR SHARE`, key).Scan(&revision, &members)
		if errors.Is(err, pgx.ErrNoRows) {
			return group.ErrArchived
		} else if err != nil {
			return fmt.Errorf("lock group: %w", err)
		}

		var inFile, alreadyIn int
		err = tx.QueryRow(ctx, `SELECT count(*), count(m.user_id)
			FROM (SELECT DISTINCT user_id FROM upload) u
			LEFT JOIN group_members m ON m.group_key = $1 AND m.user_id = u.user_id`, key).Scan(&inFile, &alreadyIn)
		if err != nil {
			return fmt.Errorf("compare members: %w", err)
		}
		var added, removed int
		switch mode {
		case group.ModeAdd:
			added = inFile - alreadyIn
		case group.ModeRemove:
			removed = alreadyIn
		case group.ModeReplace:
			added, removed = inFile-alreadyIn, members-alreadyIn
		}

		rows, _ := tx.Query(ctx, `INSERT INTO imports (group_key, mode, based_on_revision, file_ids, added,
				removed, unchanged, created_by_id, created_by_name)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING `+importColumns,
			key, mode, revision, inFile, added, removed, members-removed, by.ID, by.Name)
		if imp, err = pgx.CollectExactlyOneRow(rows, scanImport); err != nil {
			return fmt.Errorf("save import: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO import_rows (import_id, user_id)
			SELECT DISTINCT $1::uuid, user_id FROM upload`, imp.ID); err != nil {
			return fmt.Errorf("save import rows: %w", err)
		}
		return nil
	})
	return imp, err
}

func (s *Store) ConfirmImport(ctx context.Context, key, id string, notBefore time.Time, by group.Actor) (imp group.Import, err error) {
	// Right after a large upload PostgreSQL knows nothing about the new rows and
	// may choose a plan that takes minutes. This runs outside the transaction, so
	// its locks don't make other imports wait.
	if _, err := s.pool.Exec(ctx, `ANALYZE import_rows, group_members`); err != nil {
		return group.Import{}, fmt.Errorf("refresh statistics: %w", err)
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		rows, _ := tx.Query(ctx, `SELECT `+importColumns+` FROM imports
			WHERE id::text = $1 AND group_key = $2 FOR UPDATE`, id, key)
		imp, err = pgx.CollectExactlyOneRow(rows, scanImport)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return group.ErrImportNotFound
		case err != nil:
			return fmt.Errorf("read import: %w", err)
		case imp.Status == group.StatusConfirmed:
			return group.ErrImportConfirmed
		case imp.CreatedAt.Before(notBefore):
			return group.ErrImportNotFound
		}

		// FOR NO KEY UPDATE keeps out other imports and archiving. AddUses doesn't
		// have to wait for it: a large import would stop changes in other services.
		var revision int64
		err := tx.QueryRow(ctx, `SELECT revision FROM groups WHERE key = $1 AND NOT archived FOR NO KEY UPDATE`, key).Scan(&revision)
		if errors.Is(err, pgx.ErrNoRows) {
			return group.ErrArchived
		} else if err != nil {
			return fmt.Errorf("lock group: %w", err)
		}
		if revision != imp.BasedOnRevision {
			return group.ErrImportStale
		}

		if imp.Mode == group.ModeRemove {
			_, err = tx.Exec(ctx, `DELETE FROM group_members m USING import_rows r
				WHERE m.group_key = $1 AND r.import_id = $2::uuid AND r.user_id = m.user_id`, key, imp.ID)
		} else if imp.Mode == group.ModeReplace {
			_, err = tx.Exec(ctx, `DELETE FROM group_members m WHERE m.group_key = $1 AND NOT EXISTS (
				SELECT 1 FROM import_rows r WHERE r.import_id = $2::uuid AND r.user_id = m.user_id)`, key, imp.ID)
		}
		if err != nil {
			return fmt.Errorf("remove members: %w", err)
		}
		if imp.Mode != group.ModeRemove {
			if _, err := tx.Exec(ctx, `INSERT INTO group_members (group_key, user_id)
				SELECT $1, user_id FROM import_rows WHERE import_id = $2::uuid
				ON CONFLICT DO NOTHING`, key, imp.ID); err != nil {
				return fmt.Errorf("add members: %w", err)
			}
		}

		if _, err := tx.Exec(ctx, `UPDATE groups SET revision = revision + 1, member_count = $2, updated_at = now()
			WHERE key = $1`, key, imp.Unchanged+imp.Added); err != nil {
			return fmt.Errorf("update group: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM import_rows WHERE import_id = $1::uuid`, imp.ID); err != nil {
			return fmt.Errorf("delete import rows: %w", err)
		}
		rows, _ = tx.Query(ctx, `UPDATE imports SET status = 'confirmed', confirmed_at = now()
			WHERE id = $1::uuid RETURNING `+importColumns, imp.ID)
		if imp, err = pgx.CollectExactlyOneRow(rows, scanImport); err != nil {
			return fmt.Errorf("mark import: %w", err)
		}
		return addEvent(ctx, tx, key, group.ActionMembersChanged, by)
	})
	return imp, err
}

func (s *Store) Imports(ctx context.Context, key string) ([]group.Import, error) {
	rows, _ := s.pool.Query(ctx, `SELECT `+importColumns+` FROM imports
		WHERE group_key = $1 ORDER BY created_at DESC LIMIT $2`, key, listLimit)
	return pgx.CollectRows(rows, scanImport)
}

func (s *Store) DeletePendingImports(ctx context.Context, createdBefore time.Time) (int64, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM imports WHERE status = 'pending' AND created_at < $1`, createdBefore)
	return tag.RowsAffected(), err
}

func scanImport(row pgx.CollectableRow) (i group.Import, err error) {
	err = row.Scan(&i.ID, &i.GroupKey, &i.Mode, &i.Status, &i.BasedOnRevision, &i.FileIDs, &i.Added, &i.Removed,
		&i.Unchanged, &i.CreatedBy.ID, &i.CreatedBy.Name, &i.CreatedAt, &i.ConfirmedAt)
	return i, err
}
