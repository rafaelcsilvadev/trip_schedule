package repository

import (
	"context"
	"fmt"
	"time"
)

// ScheduleRow is one trip of a garage with its terminals, driver and vehicle.
// The allocation fields are nil when the trip has no allocation.
type ScheduleRow struct {
	ID                 string
	ExternalID         string
	LineCode           string
	Origin             string
	OriginTZ           string
	Destination        string
	DestinationTZ      string
	Departure          time.Time
	Arrival            time.Time
	Status             string
	DriverRegistration *string
	DriverName         *string
	VehiclePrefix      *string
}

// Schedule reads the trips behind the daily schedule and the export.
type Schedule struct{ db DBTX }

// NewSchedule returns a repository that runs on db.
func NewSchedule(db DBTX) *Schedule { return &Schedule{db: db} }

// GarageExists reports whether the garage code is known, so the service can answer 404.
func (r *Schedule) GarageExists(ctx context.Context, code string) (bool, error) {
	var exists bool
	if err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM garages WHERE code = $1)`, code).Scan(&exists); err != nil {
		return false, fmt.Errorf("check garage %q: %w", code, err)
	}
	return exists, nil
}

// Window returns the garage's trips departing in [from, to) UTC, ordered by
// departure then external_id. The range is the coarse indexed filter; the
// service applies the exact origin-local day (AD-003).
func (r *Schedule) Window(ctx context.Context, garageCode string, from, to time.Time) ([]ScheduleRow, error) {
	rows, err := r.db.Query(ctx, `
SELECT t.id, t.external_id, t.line_code,
       t.origin, o.tz, t.destination, d.tz,
       t.departure, t.arrival, t.status,
       t.driver_registration, dr.name, t.vehicle_prefix
FROM trips t
JOIN terminals o  ON o.code = t.origin
JOIN terminals d  ON d.code = t.destination
LEFT JOIN drivers dr ON dr.registration = t.driver_registration
WHERE t.garage_code = $1 AND t.departure >= $2 AND t.departure < $3
ORDER BY t.departure, t.external_id`, garageCode, from, to)
	if err != nil {
		return nil, fmt.Errorf("query schedule of %q: %w", garageCode, err)
	}
	defer rows.Close()

	out := []ScheduleRow{}
	for rows.Next() {
		var s ScheduleRow
		if err := rows.Scan(&s.ID, &s.ExternalID, &s.LineCode,
			&s.Origin, &s.OriginTZ, &s.Destination, &s.DestinationTZ,
			&s.Departure, &s.Arrival, &s.Status,
			&s.DriverRegistration, &s.DriverName, &s.VehiclePrefix); err != nil {
			return nil, fmt.Errorf("scan schedule row: %w", err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read schedule rows: %w", err)
	}
	return out, nil
}
