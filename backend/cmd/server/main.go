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

	"github.com/go-co-op/gocron/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent/migrate/migrations"
	"preludehealth/backend/internal/api"
	"preludehealth/backend/internal/features/documents"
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

	scheduler, err := newScheduler(ctx)
	if err != nil {
		slog.Error("failed to create the scheduler", "err", err)
		os.Exit(1)
	}

	clinic := api.NewClinic(cfg, entClient)
	embedder := api.NewEmbedder(cfg)
	var bg sync.WaitGroup
	if embedder != nil {
		publisher := &guidelines.Publisher{
			DB: entClient, Embedder: embedder, Retries: []time.Duration{10 * time.Second, time.Minute},
			OnChange: api.SourceWatcher(clinic),
		}
		bg.Go(func() { publisher.Run(ctx) })
	}
	if reader := api.NewPageReader(cfg); reader != nil {
		processor := &documents.Processor{DB: entClient, Files: api.PrivateBucket(cfg), Reader: reader}
		if err := processor.Schedule(scheduler); err != nil {
			slog.Error("failed to schedule the document processor", "err", err)
			os.Exit(1)
		}
	}
	if err := api.ScheduleReminders(cfg, scheduler, clinic); err != nil {
		slog.Error("failed to schedule the reminders", "err", err)
		os.Exit(1)
	}
	scheduler.Start()

	if err := api.ScheduleVideoCleanup(scheduler, clinic, api.PrivateBucket(cfg)); err != nil {
		slog.Error("failed to schedule the video cleanup", "err", err)
		os.Exit(1)
	}
	handler, _ := api.New(cfg, entClient, embedder, clinic)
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
	if err := scheduler.ShutdownWithContext(shutdownCtx); err != nil {
		slog.Error("scheduled jobs did not stop in time", "err", err)
	}
	bg.Wait()
}

// newScheduler runs periodic jobs until ctx ends. A job that is still running skips its next turn.
func newScheduler(ctx context.Context) (gocron.Scheduler, error) {
	return gocron.NewScheduler(gocron.WithGlobalJobOptions(
		gocron.WithContext(ctx),
		gocron.WithSingletonMode(gocron.LimitModeReschedule),
		gocron.WithEventListeners(gocron.AfterJobRunsWithError(func(_ uuid.UUID, job string, err error) {
			if ctx.Err() == nil {
				slog.Error("scheduled job failed", "job", job, "err", err)
			}
		})),
	))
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
