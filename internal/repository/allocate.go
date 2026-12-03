package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"trip_schedule/internal/domain"
)

// Lookup failures of Lock, in lock order. The service maps them to API errors.
var (
	ErrTripNotFound    = errors.New("trip not found")
	ErrDriverNotFound  = errors.New("driver not found")
	ErrVehicleNotFound = errors.New("vehicle not found")
)

// TripState is the locked trip as the allocate service decides on it.
type TripState struct {
	ID                 string
	GarageCode         string
	Status             string
	Departure          time.Time
	Arrival            time.Time
	DriverRegistration *string
	VehiclePrefix      *string
}

// Locked is what Lock read while holding the three row locks.
type Locked struct {
	Trip          TripState
	DriverGarage  string
	VehicleGarage string
}

// Allocations runs the allocation queries. Its DBTX must be a transaction: the
// row locks live until the service commits or rolls back.
type Allocations struct{ db DBTX }

// NewAllocations returns a repository that runs on tx.
func NewAllocations(tx DBTX) *Allocations { return &Allocations{db: tx} }

// Lock takes the trip, driver and vehicle row locks, always in that order, so
// two allocations never wait on each other in a cycle (AD-002, CONC-05).
// Locking the driver and vehicle rows is what serializes two different trips
// that contend for the same driver or vehicle (CONC-01).
func (r *Allocations) Lock(ctx context.Context, tripID, driverRegistration, vehiclePrefix string) (Locked, error) {
	var l Locked
	err := r.db.QueryRow(ctx, `
SELECT id, garage_code, status, departure, arrival, driver_registration, vehicle_prefix
FROM trips WHERE id = $1 FOR UPDATE`, tripID).Scan(
		&l.Trip.ID, &l.Trip.GarageCode, &l.Trip.Status, &l.Trip.Departure, &l.Trip.Arrival,
		&l.Trip.DriverRegistration, &l.Trip.VehiclePrefix)
	if errors.Is(err, pgx.ErrNoRows) {
		return Locked{}, ErrTripNotFound
	}
	if err != nil {
		return Locked{}, fmt.Errorf("lock trip %q: %w", tripID, err)
	}

	err = r.db.QueryRow(ctx, `SELECT garage_code FROM drivers WHERE registration = $1 FOR UPDATE`,
		driverRegistration).Scan(&l.DriverGarage)
	if errors.Is(err, pgx.ErrNoRows) {
		return Locked{}, ErrDriverNotFound
	}
	if err != nil {
		return Locked{}, fmt.Errorf("lock driver %q: %w", driverRegistration, err)
	}

	err = r.db.QueryRow(ctx, `SELECT garage_code FROM vehicles WHERE prefix = $1 FOR UPDATE`,
		vehiclePrefix).Scan(&l.VehicleGarage)
	if errors.Is(err, pgx.ErrNoRows) {
		return Locked{}, ErrVehicleNotFound
	}
	if err != nil {
		return Locked{}, fmt.Errorf("lock vehicle %q: %w", vehiclePrefix, err)
	}
	return l, nil
}

// DriverCandidates returns the driver's other scheduled trips close enough to
// [departure, arrival) to overlap it or break the minimum rest. domain.DriverConflicts
// classifies them, so the rule stays in one place.
func (r *Allocations) DriverCandidates(ctx context.Context, registration, tripID string, departure, arrival time.Time, minRest time.Duration) ([]domain.Slot, error) {
	return r.slots(ctx, `
SELECT id, external_id, departure, arrival, status FROM trips
WHERE driver_registration = $1 AND status = 'scheduled' AND id <> $2
  AND arrival > $3::timestamptz - $5::interval AND departure < $4::timestamptz + $5::interval`,
		registration, tripID, departure, arrival, minRest)
}

// VehicleCandidates returns the vehicle's other scheduled trips that overlap
// [departure, arrival).
func (r *Allocations) VehicleCandidates(ctx context.Context, prefix, tripID string, departure, arrival time.Time) ([]domain.Slot, error) {
	return r.slots(ctx, `
SELECT id, external_id, departure, arrival, status FROM trips
WHERE vehicle_prefix = $1 AND status = 'scheduled' AND id <> $2
  AND arrival > $3 AND departure < $4`,
		prefix, tripID, departure, arrival)
}

func (r *Allocations) slots(ctx context.Context, sql string, args ...any) ([]domain.Slot, error) {
	rows, err := r.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("query candidate trips: %w", err)
	}
	defer rows.Close()
	var out []domain.Slot
	for rows.Next() {
		var s domain.Slot
		if err := rows.Scan(&s.ID, &s.ExternalID, &s.Departure, &s.Arrival, &s.Status); err != nil {
			return nil, fmt.Errorf("scan candidate trip: %w", err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read candidate trips: %w", err)
	}
	return out, nil
}

// Assign writes the driver and vehicle on the trip, replacing any previous pair.
func (r *Allocations) Assign(ctx context.Context, tripID, driverRegistration, vehiclePrefix string) error {
	tag, err := r.db.Exec(ctx, `UPDATE trips SET driver_registration = $2, vehicle_prefix = $3 WHERE id = $1`,
		tripID, driverRegistration, vehiclePrefix)
	if err != nil {
		return fmt.Errorf("assign trip %q: %w", tripID, err)
	}
	if tag.RowsAffected() != 1 {
		return ErrTripNotFound
	}
	return nil
}
