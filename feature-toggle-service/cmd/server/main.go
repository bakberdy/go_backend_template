// The server command runs the feature toggle service. What it starts is in
// package app.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"feature-toggle-service/internal/app"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := app.Run(ctx, os.Getenv, logger); err != nil {
		logger.Error("service stopped", "error", err)
		os.Exit(1)
	}
}
