package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"tracker/backend/internal/api"
	"tracker/backend/internal/config"
	"tracker/backend/internal/refresh"
	"tracker/backend/internal/store"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg := config.Load()

	warnings, err := cfg.Validate()
	for _, w := range warnings {
		logger.Warn("config", "warning", w)
	}
	if err != nil {
		logger.Error("invalid configuration", "error", err)
		os.Exit(1)
	}

	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("open database", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	if err := db.Migrate(ctx); err != nil {
		logger.Error("migrate database", "error", err)
		os.Exit(1)
	}

	refresher := refresh.New(db, cfg, logger)
	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           api.New(db, refresher, cfg, logger),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go refresher.Run(ctx)
	go func() {
		if err := refresher.EnsureFirstBoot(ctx); err != nil {
			if cfg.FailFastRefresh {
				logger.Error("first boot refresh failed", "error", err)
				stop()
				return
			}
			logger.Warn("first boot refresh failed", "error", err)
		}
	}()

	go func() {
		logger.Info("api listening", "addr", server.Addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = server.Shutdown(shutdownCtx)
}
