package postgres
// в migrate называть пакеты postgres было обоснованно, потому что там миграции базы данных, а тут profile.go queries это скорее storage или repository, но в целом можно назвать и postgres
import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"account-service/internal/account"
)

func (s *Store) Profile(ctx context.Context, userID string) (p account.Profile, err error) {
	err = s.pool.QueryRow(ctx, `SELECT display_name FROM accounts WHERE user_id = $1`, userID).Scan(&p.DisplayName)
	if errors.Is(err, pgx.ErrNoRows) {
		return account.Profile{}, nil
	}
	return p, err
}

func (s *Store) SaveProfile(ctx context.Context, userID string, p account.Profile) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO accounts (user_id, display_name) VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET display_name = excluded.display_name`, userID, p.DisplayName)
	return err
}
