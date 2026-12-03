package tests

import (
	"context"
	"testing"
	"time"

	"trip_schedule/internal/repository"
)

type seedTrip struct {
	externalID, garage, origin, destination, status string
	departure, arrival                              time.Time
	driver, vehicle                                 *string
}

func seedScheduleTrip(t *testing.T, db repository.DBTX, s seedTrip) {
	t.Helper()
	_, err := db.Exec(context.Background(), `
INSERT INTO trips (external_id, garage_code, line_code, origin, destination,
                   departure, arrival, status, updated_at, driver_registration, vehicle_prefix)
VALUES ($1, $2, 'L100', $3, $4, $5, $6, $7, now(), $8, $9)`,
		s.externalID, s.garage, s.origin, s.destination, s.departure, s.arrival, s.status, s.driver, s.vehicle)
	if err != nil {
		t.Fatalf("seed trip %s: %v", s.externalID, err)
	}
}

// SCHED-01, SCHED-09: only the garage's trips inside the UTC window come back.
func TestScheduleWindowFiltersGarageAndWindow(t *testing.T) {
	pool := newPool(t)
	repo := repository.NewSchedule(pool)
	day := time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC)
	at := func(h int) time.Time { return day.Add(time.Duration(h) * time.Hour) }

	seedScheduleTrip(t, pool, seedTrip{externalID: "IN", garage: "GAR01", origin: "BSB", destination: "GYN", status: "scheduled", departure: at(10), arrival: at(12)})
	seedScheduleTrip(t, pool, seedTrip{externalID: "BEFORE", garage: "GAR01", origin: "BSB", destination: "GYN", status: "scheduled", departure: at(-2), arrival: at(-1)})
	seedScheduleTrip(t, pool, seedTrip{externalID: "AT-END", garage: "GAR01", origin: "BSB", destination: "GYN", status: "scheduled", departure: at(24), arrival: at(26)})
	seedScheduleTrip(t, pool, seedTrip{externalID: "OTHER", garage: "GAR02", origin: "CBA", destination: "BSB", status: "scheduled", departure: at(10), arrival: at(12)})

	got, err := repo.Window(context.Background(), "GAR01", at(0), at(24))
	if err != nil {
		t.Fatalf("window: %v", err)
	}
	if len(got) != 1 || got[0].ExternalID != "IN" {
		t.Fatalf("window = %+v, want only IN", got)
	}
}

// SCHED-02, SCHED-06: rows carry terminal zones, driver name and vehicle prefix.
func TestScheduleWindowJoinsTerminalsDriverVehicle(t *testing.T) {
	pool := newPool(t)
	repo := repository.NewSchedule(pool)
	dep := time.Date(2026, 3, 10, 11, 0, 0, 0, time.UTC)
	seedScheduleTrip(t, pool, seedTrip{externalID: "T1", garage: "GAR02", origin: "CBA", destination: "BSB", status: "scheduled",
		departure: dep, arrival: dep.Add(3 * time.Hour), driver: strp("22345"), vehicle: strp("50512")})

	got, err := repo.Window(context.Background(), "GAR02", dep.Add(-time.Hour), dep.Add(time.Hour))
	if err != nil || len(got) != 1 {
		t.Fatalf("window = %+v, err = %v, want 1 row", got, err)
	}
	r := got[0]
	if r.OriginTZ != "America/Cuiaba" || r.DestinationTZ != "America/Sao_Paulo" {
		t.Fatalf("zones = %q/%q, want America/Cuiaba/America/Sao_Paulo", r.OriginTZ, r.DestinationTZ)
	}
	if r.Origin != "CBA" || r.Destination != "BSB" || r.LineCode != "L100" || r.Status != "scheduled" {
		t.Fatalf("row = %+v", r)
	}
	if r.DriverRegistration == nil || *r.DriverRegistration != "22345" ||
		r.DriverName == nil || *r.DriverName != "Paulo Mendes" ||
		r.VehiclePrefix == nil || *r.VehiclePrefix != "50512" {
		t.Fatalf("allocation = %v/%v/%v, want 22345/Paulo Mendes/50512", r.DriverRegistration, r.DriverName, r.VehiclePrefix)
	}
	if !r.Departure.Equal(dep) || !r.Arrival.Equal(dep.Add(3*time.Hour)) {
		t.Fatalf("times = %v/%v", r.Departure, r.Arrival)
	}
}

// SCHED-05: cancelled trip comes back with no allocation; unallocated has nil fields.
func TestScheduleWindowCancelledAndUnallocated(t *testing.T) {
	pool := newPool(t)
	repo := repository.NewSchedule(pool)
	dep := time.Date(2026, 3, 10, 11, 0, 0, 0, time.UTC)
	seedScheduleTrip(t, pool, seedTrip{externalID: "C1", garage: "GAR01", origin: "BSB", destination: "GYN", status: "cancelled", departure: dep, arrival: dep.Add(time.Hour)})

	got, err := repo.Window(context.Background(), "GAR01", dep.Add(-time.Hour), dep.Add(time.Hour))
	if err != nil || len(got) != 1 {
		t.Fatalf("window = %+v, err = %v, want 1 row", got, err)
	}
	if got[0].Status != "cancelled" || got[0].DriverRegistration != nil || got[0].DriverName != nil || got[0].VehiclePrefix != nil {
		t.Fatalf("row = %+v, want cancelled with nil allocation", got[0])
	}
}

// SCHED-07: ordered by departure, ties by external_id.
func TestScheduleWindowOrder(t *testing.T) {
	pool := newPool(t)
	repo := repository.NewSchedule(pool)
	dep := time.Date(2026, 3, 10, 11, 0, 0, 0, time.UTC)
	for _, s := range []seedTrip{
		{externalID: "B", departure: dep},
		{externalID: "A", departure: dep},
		{externalID: "EARLY", departure: dep.Add(-time.Hour)},
	} {
		s.garage, s.origin, s.destination, s.status, s.arrival = "GAR01", "BSB", "GYN", "scheduled", s.departure.Add(30*time.Minute)
		seedScheduleTrip(t, pool, s)
	}

	got, err := repo.Window(context.Background(), "GAR01", dep.Add(-2*time.Hour), dep.Add(2*time.Hour))
	if err != nil {
		t.Fatalf("window: %v", err)
	}
	var ids []string
	for _, r := range got {
		ids = append(ids, r.ExternalID)
	}
	if len(ids) != 3 || ids[0] != "EARLY" || ids[1] != "A" || ids[2] != "B" {
		t.Fatalf("order = %v, want [EARLY A B]", ids)
	}
}

// SCHED-08: no trips is an empty result, not an error.
func TestScheduleWindowEmpty(t *testing.T) {
	pool := newPool(t)
	repo := repository.NewSchedule(pool)
	now := time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC)

	got, err := repo.Window(context.Background(), "GAR01", now, now.Add(24*time.Hour))
	if err != nil || len(got) != 0 {
		t.Fatalf("window = %+v, err = %v, want empty and no error", got, err)
	}
}

// SCHEDV-01: garage lookup tells known from unknown codes.
func TestScheduleGarageExists(t *testing.T) {
	pool := newPool(t)
	repo := repository.NewSchedule(pool)

	for code, want := range map[string]bool{"GAR01": true, "NOPE": false} {
		got, err := repo.GarageExists(context.Background(), code)
		if err != nil || got != want {
			t.Fatalf("GarageExists(%q) = %v, %v; want %v", code, got, err, want)
		}
	}
}
