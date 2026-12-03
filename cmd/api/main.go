// Command api runs the trip schedule HTTP service.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"github.com/jackc/pgx/v5/pgxpool"

	"trip_schedule/internal/config"
	"trip_schedule/internal/handler"
	"trip_schedule/internal/repository"
	"trip_schedule/internal/service"
	"trip_schedule/migrations"
)

const (
	migrateAttempts = 30
	migrateDelay    = time.Second
	shutdownTimeout = 10 * time.Second
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	if err := migrateUp(log, cfg.DatabaseURL, migrateAttempts, migrateDelay); err != nil {
		return fmt.Errorf("run migrations: %w", err)
	}

	pool, err := pgxpool.New(context.Background(), cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("open pool: %w", err)
	}
	defer pool.Close()

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           newMux(pool, cfg.MinRest),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", srv.Addr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// newMux builds the route table. Feature handlers register here as they land.
func newMux(pool *pgxpool.Pool, minRest time.Duration) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler.NewSync(service.NewSync(service.NewPgSyncStore(pool))).Register(mux)
	handler.NewAllocate(service.NewAllocate(service.NewPgAllocateStore(pool), minRest)).Register(mux)
	handler.NewCancel(service.NewCancel(service.NewPgCancelStore(pool))).Register(mux)
	handler.NewSchedule(service.NewSchedule(repository.NewSchedule(pool))).Register(mux)
	handler.NewExport(service.NewExport(repository.NewSchedule(pool), time.Now)).Register(mux)
	return mux
}

// migrateUp applies the embedded migrations, retrying while the database is
// still starting (compose brings db and api up together).
func migrateUp(log *slog.Logger, databaseURL string, attempts int, delay time.Duration) error {
	src, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return fmt.Errorf("open migration source: %w", err)
	}

	url := strings.Replace(databaseURL, "postgres://", "pgx5://", 1)
	url = strings.Replace(url, "postgresql://", "pgx5://", 1)

	var lastErr error
	for i := 1; i <= attempts; i++ {
		m, err := migrate.NewWithSourceInstance("iofs", src, url)
		if err == nil {
			err = m.Up()
			if err == nil || errors.Is(err, migrate.ErrNoChange) {
				_, _ = m.Close()
				return nil
			}
			_, _ = m.Close()
		}
		lastErr = err
		log.Warn("migration attempt failed", "attempt", i, "error", err)
		time.Sleep(delay)
	}
	return fmt.Errorf("after %d attempts: %w", attempts, lastErr)
}
