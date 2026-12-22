package app

import (
	"context"
	"log/slog"
	"time"

	"user-group-service/internal/group"
)

// deleteExpiredImports runs at the start and then every hour, until ctx ends.
func deleteExpiredImports(ctx context.Context, groups *group.Service, logger *slog.Logger) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if count, err := groups.DeleteExpiredImports(ctx); err != nil && ctx.Err() == nil {
			logger.Error("delete expired imports", "error", err)
		} else if count > 0 {
			logger.Info("deleted expired imports", "count", count)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
