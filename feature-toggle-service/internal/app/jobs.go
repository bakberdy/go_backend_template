package app

import (
	"context"
	"log/slog"
	"time"

	"feature-toggle-service/internal/auth"
	"feature-toggle-service/internal/toggle"
)

const (
	// A change must reach every instance within 10 seconds, even if one attempt to
	// read it hangs until its timeout.
	refreshPause   = 2 * time.Second
	refreshTimeout = 3 * time.Second

	groupUsesPause   = time.Hour
	groupUsesRetry   = time.Minute
	groupUsesTimeout = 10 * time.Second

	tokenRetry   = 5 * time.Second
	tokenTimeout = 3 * time.Second
)

// job does its work once and returns the pause before the next time.
type job func(ctx context.Context) (pause time.Duration)

// repeat runs a job until ctx ends, for the first time after pause.
func repeat(ctx context.Context, pause time.Duration, run job) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
			pause = run(ctx)
		}
	}
}

// refreshToggles brings the changes that other instances have saved. While the
// database is down it writes only one line to the log.
func refreshToggles(toggles *toggle.Service, logger *slog.Logger) job {
	failed := false
	return func(ctx context.Context) time.Duration {
		attempt, cancel := context.WithTimeout(ctx, refreshTimeout)
		defer cancel()
		err := toggles.Refresh(attempt)
		switch {
		case ctx.Err() != nil: // the service stops
		case err != nil && !failed:
			logger.Error("the toggles can't be refreshed", "error", err)
		case err == nil && failed:
			logger.Info("the toggles are refreshed again")
		}
		failed = err != nil
		return refreshPause
	}
}

// sendGroupUses repairs what the user group service doesn't know because a
// message was lost.
func sendGroupUses(toggles *toggle.Service, logger *slog.Logger) job {
	return func(ctx context.Context) time.Duration {
		attempt, cancel := context.WithTimeout(ctx, groupUsesTimeout)
		defer cancel()
		if err := toggles.SendGroupUses(attempt); err != nil && ctx.Err() == nil {
			logger.Error("the complete list of used groups can't be sent", "error", err)
			return groupUsesRetry
		}
		return groupUsesPause
	}
}

// renewToken renews the token of this service when two thirds of its life are
// over. Until it expires there is time for more attempts.
func renewToken(token *auth.ServiceToken, logger *slog.Logger) job {
	return func(ctx context.Context) time.Duration {
		attempt, cancel := context.WithTimeout(ctx, tokenTimeout)
		defer cancel()
		expires, err := token.Renew(attempt)
		if err != nil {
			if ctx.Err() == nil {
				logger.Error("this service gets no token from Keycloak", "error", err)
			}
			return tokenRetry
		}
		return max(time.Until(expires)*2/3, time.Second)
	}
}
