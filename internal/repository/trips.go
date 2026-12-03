// Package repository is the only code that runs SQL.
package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"trip_schedule/internal/domain"
)

// DBTX is satisfied by a pgx pool and by a pgx transaction, so a service can
// run the upsert inside its own per-item transaction.
type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// UpsertOutcome is what happened to one synced trip.
type UpsertOutcome string

// Upsert outcomes, named as the sync response reports them.
const (
	OutcomeCreated   UpsertOutcome = "created"
	OutcomeUpdated   UpsertOutcome = "updated"
	OutcomeUnchanged UpsertOutcome = "unchanged"
	OutcomeStale     UpsertOutcome = "stale"
)

// Trips reads and writes the trips table.
type Trips struct{ db DBTX }

// NewTrips returns a repository that runs on db.
func NewTrips(db DBTX) *Trips { return &Trips{db: db} }

// The row is overwritten only when the incoming updated_at is strictly newer
// (AD-004). A cancelled version also clears the allocation. ON CONFLICT takes
// the row lock, so concurrent upserts of one external_id serialize.
const upsertSQL = `
INSERT INTO trips (external_id, garage_code, line_code, origin, destination,
                   departure, arrival, status, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (external_id) DO UPDATE SET
    garage_code         = EXCLUDED.garage_code,
    line_code           = EXCLUDED.line_code,
    origin              = EXCLUDED.origin,
    destination         = EXCLUDED.destination,
    departure           = EXCLUDED.departure,
    arrival             = EXCLUDED.arrival,
    status              = EXCLUDED.status,
    updated_at          = EXCLUDED.updated_at,
    driver_registration = CASE WHEN EXCLUDED.status = 'cancelled' THEN NULL ELSE trips.driver_registration END,
    vehicle_prefix      = CASE WHEN EXCLUDED.status = 'cancelled' THEN NULL ELSE trips.vehicle_prefix END
WHERE trips.updated_at < EXCLUDED.updated_at
RETURNING (xmax = 0)`

// Upsert applies one validated sync trip and reports the outcome.
func (r *Trips) Upsert(ctx context.Context, v domain.ValidTrip) (UpsertOutcome, error) {
	var inserted bool
	err := r.db.QueryRow(ctx, upsertSQL,
		v.ExternalID, v.GarageCode, v.LineCode, v.Origin, v.Destination,
		v.Departure, v.Arrival, v.Status, v.UpdatedAt,
	).Scan(&inserted)
	if err == nil {
		if inserted {
			return OutcomeCreated, nil
		}
		return OutcomeUpdated, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("upsert trip %q: %w", v.ExternalID, err)
	}

	// No row returned: the stored version is not older than the incoming one.
	var stored time.Time
	if err := r.db.QueryRow(ctx, `SELECT updated_at FROM trips WHERE external_id = $1`, v.ExternalID).Scan(&stored); err != nil {
		return "", fmt.Errorf("read trip %q version: %w", v.ExternalID, err)
	}
	if stored.Equal(v.UpdatedAt) {
		return OutcomeUnchanged, nil
	}
	return OutcomeStale, nil
}
