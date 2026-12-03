package service

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"trip_schedule/internal/domain"
	"trip_schedule/internal/repository"
)

// PgSyncStore is the Postgres-backed SyncStore.
type PgSyncStore struct{ pool *pgxpool.Pool }

// NewPgSyncStore returns a store that runs on pool.
func NewPgSyncStore(pool *pgxpool.Pool) *PgSyncStore { return &PgSyncStore{pool: pool} }

// RefData loads garages and terminal zones.
func (s *PgSyncStore) RefData(ctx context.Context) (domain.RefData, error) {
	return repository.LoadRefData(ctx, s.pool)
}

// InTx runs fn in one transaction and rolls it back when fn fails.
func (s *PgSyncStore) InTx(ctx context.Context, fn func(TripUpserter) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(repository.NewTrips(tx)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}
