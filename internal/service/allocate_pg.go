package service

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"trip_schedule/internal/repository"
)

// PgAllocateStore is the Postgres-backed AllocateStore.
type PgAllocateStore struct{ pool *pgxpool.Pool }

// NewPgAllocateStore returns a store that runs on pool.
func NewPgAllocateStore(pool *pgxpool.Pool) *PgAllocateStore { return &PgAllocateStore{pool: pool} }

// InTx runs fn in one transaction and rolls it back when fn fails, which
// releases the row locks.
func (s *PgAllocateStore) InTx(ctx context.Context, fn func(AllocationTx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(repository.NewAllocations(tx)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}
