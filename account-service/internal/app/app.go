// Package app puts the parts of the service together and runs them.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"account-service/internal/account"
	"account-service/internal/auth"
	"account-service/internal/config"
	"account-service/internal/httpapi"
	"account-service/internal/postgres"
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

	var authenticator auth.Authenticator
	//Честно не знаю как работает keycloak но я подозреваю что это стороний сервис так что тебе надо было создать отдельный конструктор в 
	//в internal/client какойто для такой хуйни открывать такое в посути в main.go странно и лучше этот app был в cmd 
	if cfg.AuthMode == config.AuthKeycloak {
		authenticator = auth.NewKeycloak(cfg.AppOIDCIssuer, cfg.AppOIDCKeysURL, cfg.PublicURL)
	} else {
		logger.Warn("sign-in is off: everyone who reaches this service can be any user")
		authenticator = auth.NoAuth{}
	}
	server := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: httpapi.New(httpapi.Options{
			Accounts:      account.NewService(postgres.NewStore(pool)),
			Authenticator: authenticator,
			Ready:         pool.Ping,
			Logger:        logger,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
    //по больше бы логов по сервисам  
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

// package main

// import (
//     "context"
//     "log"
//     "net/http"
//     "os"
//     "os/signal"
//     "time"
// )

// func main() {
//     mux := http.NewServeMux()
//     mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
//         time.Sleep(3 * time.Second)
//         w.Write([]byte("Request done"))
//     })

//     server := &http.Server{
//         Addr:    ":8080",
//         Handler: mux,
//     }

//     go func() {
//         log.Println("Server starting on :8080")
//         if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
//             log.Fatalf("ListenAndServe error: %v", err)
//         }
//     }()

//     stop := make(chan os.Signal, 1)
//     signal.Notify(stop, os.Interrupt, os.Kill)

//     <-stop
//     log.Println("Shutting down server...")

//     ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
//     defer cancel()

//     if err := server.Shutdown(ctx); err != nil {
//         log.Fatalf("Forced shutdown: %v", err)
//     }

//     log.Println("Server exited gracefully")
// }
// вот так попизже выглядит  graceful shut и все также работает  у тебя не читабельно видно что ии 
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
