package service

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"trip_schedule/internal/repository"
)

// PgCancelStore is the Postgres-backed CancelStore.
type PgCancelStore struct{ repo *repository.Cancellations }

// NewPgCancelStore returns a store that runs on pool.
func NewPgCancelStore(pool *pgxpool.Pool) *PgCancelStore {
	return &PgCancelStore{repo: repository.NewCancellations(pool)}
}

// Cancel runs the single-statement cancel.
func (s *PgCancelStore) Cancel(ctx context.Context, tripID string) error {
	return s.repo.Cancel(ctx, tripID)
}
