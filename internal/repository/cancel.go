package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Cancellations runs the cancel query.
type Cancellations struct{ db DBTX }

// NewCancellations returns a repository that runs on db.
func NewCancellations(db DBTX) *Cancellations { return &Cancellations{db: db} }

// Cancel marks the trip cancelled and clears its driver and vehicle. It leaves
// updated_at alone (AD-004) and is a no-op on a trip that is already cancelled.
// The UPDATE takes the trip row lock, so it serializes with an allocate of the
// same trip, which locks that row first (CANCEL-06). It locks no other row, so
// it cannot join a lock cycle.
func (r *Cancellations) Cancel(ctx context.Context, tripID string) error {
	var id string
	err := r.db.QueryRow(ctx, `
UPDATE trips SET status = 'cancelled', driver_registration = NULL, vehicle_prefix = NULL
WHERE id = $1 RETURNING id`, tripID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrTripNotFound
	}
	if err != nil {
		return fmt.Errorf("cancel trip %q: %w", tripID, err)
	}
	return nil
}
