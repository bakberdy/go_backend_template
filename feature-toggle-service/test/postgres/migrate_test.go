package postgres_test

import (
	"errors"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"feature-toggle-service/internal/postgres"
	"feature-toggle-service/test/support"
)

// Several instances of the service may start at the same moment.
func TestMigrateSeveralTimesAtOnce(t *testing.T) {
	t.Parallel()
	address := support.DatabaseURL(t)
	errs := make([]error, 4)
	var wait sync.WaitGroup
	for i := range errs {
		wait.Go(func() {
			pool, err := pgxpool.New(t.Context(), address)
			if err != nil {
				errs[i] = err
				return
			}
			defer pool.Close()
			errs[i] = errors.Join(postgres.Migrate(t.Context(), pool), postgres.Migrate(t.Context(), pool))
		})
	}
	wait.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Error(err)
	}
}
