// Package app puts the parts of the service together and runs them.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"feature-toggle-service/internal/auth"
	"feature-toggle-service/internal/config"
	"feature-toggle-service/internal/httpapi"
	"feature-toggle-service/internal/postgres"
	"feature-toggle-service/internal/toggle"
	"feature-toggle-service/internal/usergroupclient"
)

// Run starts the service with the settings that getenv returns. When ctx ends,
// it lets the running requests finish and returns.
func Run(ctx context.Context, getenv func(string) string, logger *slog.Logger) error {
	cfg, err := config.Load(getenv)
	if err != nil {
		return fmt.Errorf("configuration: %w", err)
	}

	pool, err := openDatabase(ctx, cfg)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer pool.Close()
	if err := postgres.Migrate(ctx, pool); err != nil {
		return fmt.Errorf("migrate database: %w", err)
	}

	// The background jobs end before the database closes.
	jobs, stopJobs := context.WithCancel(ctx)
	var running sync.WaitGroup
	defer running.Wait()
	defer stopJobs()

	var authenticator, appAuthenticator auth.Authenticator
	var token func() (string, error) // for user-group-service
	if cfg.AuthMode == config.AuthKeycloak {
		authenticator = auth.NewKeycloak(cfg.OIDCIssuer, cfg.OIDCKeysURL, cfg.PublicURL)
		appAuthenticator = auth.Optional{Authenticator: auth.NewKeycloak(cfg.AppOIDCIssuer, cfg.AppOIDCKeysURL, cfg.PublicURL)}
		own := auth.NewServiceToken(cfg.OIDCTokenURL, cfg.OIDCClientSecret)
		token = own.Get
		renew := renewToken(own, logger)
		pause := renew(ctx) // the first requests need it already
		running.Go(func() { repeat(jobs, pause, renew) })
	} else {
		logger.Warn("sign-in is off: everyone who reaches this service has every role")
		authenticator, appAuthenticator = auth.NoAuth{}, auth.DebugUser{}
	}

	toggles := toggle.NewService(postgres.NewStore(pool), usergroupclient.New(cfg.UserGroupServiceURL, token), logger)
	running.Go(func() { repeat(jobs, 0, refreshToggles(toggles, logger)) })
	running.Go(func() { repeat(jobs, 0, sendGroupUses(toggles, logger)) })

	server := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: httpapi.New(httpapi.Options{
			Toggles:          toggles,
			Authenticator:    authenticator,
			AppAuthenticator: appAuthenticator,
			Production:       cfg.Environment == config.Production,
			// Not the database: without it the service still answers the apps.
			Ready:  func(context.Context) error { return toggles.Ready() },
			Logger: logger,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	failed := make(chan error, 1)
	go func() { failed <- server.ListenAndServe() }()
	logger.Info("service started", "address", cfg.HTTPAddr, "environment", cfg.Environment)

	select {
	case err := <-failed:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	// Running requests get time to finish.
	shutdown, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("shut down: %w", err)
	}
	logger.Info("service finished")
	return nil
}

// openDatabase prepares the connections to the database. In production each of
// them must be encrypted, and the server must prove its name. No error quotes the
// address, because the password is in it.
func openDatabase(ctx context.Context, cfg config.Config) (*pgxpool.Pool, error) {
	settings, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	// The driver ends the password at the first @, unless a / comes before it. An
	// @ after that means that the password has such a character itself. Its rest
	// then counts as another name, which every later error would quote.
	_, rest, _ := strings.Cut(cfg.DatabaseURL, "://")
	misread := strings.LastIndex(rest, "@") > strings.IndexAny(rest, "@/")
	if err != nil || misread {
		return nil, errors.New("DATABASE_URL is wrong: special characters in the user name and password must be percent-encoded, and files that it names must be readable")
	}
	if cfg.Environment == config.Production {
		// The address can allow several connections, which are tried one after another.
		first := &pgconn.FallbackConfig{TLSConfig: settings.ConnConfig.TLSConfig}
		for _, connection := range append([]*pgconn.FallbackConfig{first}, settings.ConnConfig.Fallbacks...) {
			if connection.TLSConfig == nil || connection.TLSConfig.InsecureSkipVerify {
				return nil, errors.New("DATABASE_URL must use TLS with a checked certificate in production: sslmode=verify-full")
			}
		}
	}
	return pgxpool.NewWithConfig(ctx, settings)
}
