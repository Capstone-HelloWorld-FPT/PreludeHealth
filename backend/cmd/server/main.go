package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"preludehealth/backend/ent/migrate/migrations"
	"preludehealth/backend/internal/api"
	"preludehealth/backend/internal/features/guidelines"
	"preludehealth/backend/internal/platform/config"
	"preludehealth/backend/internal/platform/db"
)

// main serves the API. The image has no shell, so the binary also migrates and checks its own health.
func main() {
	migrate := flag.Bool("migrate", false, "apply pending migrations before serving")
	migrateOnly := flag.Bool("migrate-only", false, "apply pending migrations and exit")
	healthcheck := flag.Bool("healthcheck", false, "exit with 0 if the server on LISTEN_ADDR is healthy")
	flag.Parse()

	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})))

	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load configuration", "err", err)
		os.Exit(1)
	}
	if *healthcheck {
		if err := checkHealth(cfg.ListenAddr); err != nil {
			slog.Error("unhealthy", "err", err)
			os.Exit(1)
		}
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	entClient, sqlDB, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("failed to connect database", "err", err)
		os.Exit(1)
	}
	defer func() {
		_ = entClient.Close()
		_ = sqlDB.Close()
	}()

	if *migrate || *migrateOnly {
		if err := migrations.Up(ctx, sqlDB); err != nil {
			slog.Error("failed to migrate", "err", err)
			os.Exit(1)
		}
	}
	if *migrateOnly {
		return
	}
	if err := cfg.Validate(); err != nil {
		slog.Error("invalid configuration", "err", err)
		os.Exit(1)
	}

	if err := db.SeedDefaultRole(ctx, entClient); err != nil {
		slog.Error("failed to seed default role", "err", err)
		os.Exit(1)
	}

	var embedder *guidelines.Embedder
	var bg sync.WaitGroup
	if cfg.OpenAIAPIKey != "" {
		embedder, err = guidelines.NewEmbedder(ctx, cfg.OpenAIAPIKey, cfg.OpenAIBaseURL, cfg.EmbeddingsModel)
		if err != nil {
			slog.Error("failed to initialize the embedding model", "err", err)
			os.Exit(1)
		}
		publisher := &guidelines.Publisher{
			DB: entClient, Embedder: embedder, Retries: []time.Duration{10 * time.Second, time.Minute},
		}
		bg.Go(func() { publisher.Run(ctx) })
	}

	handler, _ := api.New(cfg, entClient, embedder)
	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		slog.Info("starting PreludeHealth Go API", "addr", cfg.ListenAddr, "docs", cfg.AppURL+"/docs")
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("http server stopped with error", "err", err)
			stop()
		}
	}()

	<-ctx.Done()
	slog.Info("shutting down gracefully")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("graceful shutdown failed", "err", err)
	}
	bg.Wait()
}

func checkHealth(listenAddr string) error {
	_, port, err := net.SplitHostPort(listenAddr)
	if err != nil {
		return err
	}
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/up")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("/up answered %d", resp.StatusCode)
	}
	return nil
}
