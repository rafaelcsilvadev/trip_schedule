package tests

import (
	"context"
	"sync"
	"testing"
	"time"

	"trip_schedule/internal/domain"
	"trip_schedule/internal/repository"
)

func validTrip(updatedAt time.Time) domain.ValidTrip {
	return domain.ValidTrip{
		ExternalID:  "T-100",
		GarageCode:  "GAR01",
		LineCode:    "L100",
		Origin:      "BSB",
		Destination: "GYN",
		Departure:   time.Date(2026, 3, 10, 11, 0, 0, 0, time.UTC),
		Arrival:     time.Date(2026, 3, 10, 14, 0, 0, 0, time.UTC),
		Status:      domain.StatusScheduled,
		UpdatedAt:   updatedAt,
	}
}

func upsert(t *testing.T, repo *repository.Trips, v domain.ValidTrip) repository.UpsertOutcome {
	t.Helper()
	got, err := repo.Upsert(context.Background(), v)
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
	return got
}

// SYNC-01: unknown external_id is created.
func TestRepoUpsertCreates(t *testing.T) {
	pool := newPool(t)
	repo := repository.NewTrips(pool)
	v := validTrip(time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC))

	if got := upsert(t, repo, v); got != repository.OutcomeCreated {
		t.Fatalf("outcome = %q, want %q", got, repository.OutcomeCreated)
	}
	var dep time.Time
	if err := pool.QueryRow(context.Background(), "SELECT departure FROM trips WHERE external_id=$1", v.ExternalID).Scan(&dep); err != nil {
		t.Fatalf("select: %v", err)
	}
	if !dep.Equal(v.Departure) {
		t.Fatalf("departure = %v, want %v", dep, v.Departure)
	}
}

// SYNC-02: newer updated_at overwrites and reports updated.
func TestRepoUpsertNewerWins(t *testing.T) {
	pool := newPool(t)
	repo := repository.NewTrips(pool)
	base := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	upsert(t, repo, validTrip(base))

	next := validTrip(base.Add(time.Hour))
	next.LineCode = "L200"
	if got := upsert(t, repo, next); got != repository.OutcomeUpdated {
		t.Fatalf("outcome = %q, want %q", got, repository.OutcomeUpdated)
	}
	var line string
	var upd time.Time
	if err := pool.QueryRow(context.Background(), "SELECT line_code, updated_at FROM trips WHERE external_id='T-100'").Scan(&line, &upd); err != nil {
		t.Fatalf("select: %v", err)
	}
	if line != "L200" || !upd.Equal(next.UpdatedAt) {
		t.Fatalf("row = %q %v, want L200 %v", line, upd, next.UpdatedAt)
	}
}

// SYNC-03 and SYNC-05: equal updated_at is unchanged; resend leaves one row.
func TestRepoUpsertEqualIsUnchanged(t *testing.T) {
	pool := newPool(t)
	repo := repository.NewTrips(pool)
	v := validTrip(time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC))
	upsert(t, repo, v)

	changed := v
	changed.LineCode = "L999"
	if got := upsert(t, repo, changed); got != repository.OutcomeUnchanged {
		t.Fatalf("outcome = %q, want %q", got, repository.OutcomeUnchanged)
	}
	var line string
	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*), min(line_code) FROM trips").Scan(&n, &line); err != nil {
		t.Fatalf("select: %v", err)
	}
	if n != 1 || line != "L100" {
		t.Fatalf("rows=%d line=%q, want 1 L100", n, line)
	}
}

// SYNC-04 and edge case: older version is stale and, after cancel, cannot reactivate.
func TestRepoUpsertOlderIsStale(t *testing.T) {
	pool := newPool(t)
	repo := repository.NewTrips(pool)
	base := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	cancelled := validTrip(base.Add(time.Hour))
	cancelled.Status = domain.StatusCancelled
	upsert(t, repo, cancelled)

	older := validTrip(base)
	if got := upsert(t, repo, older); got != repository.OutcomeStale {
		t.Fatalf("outcome = %q, want %q", got, repository.OutcomeStale)
	}
	var status string
	if err := pool.QueryRow(context.Background(), "SELECT status FROM trips WHERE external_id='T-100'").Scan(&status); err != nil {
		t.Fatalf("select: %v", err)
	}
	if status != domain.StatusCancelled {
		t.Fatalf("status = %q, want cancelled", status)
	}
}

// SYNC-08: a newer cancelled version clears driver and vehicle.
func TestRepoUpsertCancelReleasesAllocation(t *testing.T) {
	pool := newPool(t)
	repo := repository.NewTrips(pool)
	base := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	upsert(t, repo, validTrip(base))
	if _, err := pool.Exec(context.Background(),
		"UPDATE trips SET driver_registration='12345', vehicle_prefix='40512' WHERE external_id='T-100'"); err != nil {
		t.Fatalf("allocate: %v", err)
	}

	cancel := validTrip(base.Add(time.Hour))
	cancel.Status = domain.StatusCancelled
	if got := upsert(t, repo, cancel); got != repository.OutcomeUpdated {
		t.Fatalf("outcome = %q, want %q", got, repository.OutcomeUpdated)
	}
	var driver, vehicle *string
	if err := pool.QueryRow(context.Background(),
		"SELECT driver_registration, vehicle_prefix FROM trips WHERE external_id='T-100'").Scan(&driver, &vehicle); err != nil {
		t.Fatalf("select: %v", err)
	}
	if driver != nil || vehicle != nil {
		t.Fatalf("allocation = %v %v, want nil nil", driver, vehicle)
	}
}

// A newer scheduled version keeps the allocation (AD-004: applied without re-check).
func TestRepoUpsertScheduledKeepsAllocation(t *testing.T) {
	pool := newPool(t)
	repo := repository.NewTrips(pool)
	base := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	upsert(t, repo, validTrip(base))
	if _, err := pool.Exec(context.Background(),
		"UPDATE trips SET driver_registration='12345', vehicle_prefix='40512' WHERE external_id='T-100'"); err != nil {
		t.Fatalf("allocate: %v", err)
	}

	upsert(t, repo, validTrip(base.Add(time.Hour)))
	var driver *string
	if err := pool.QueryRow(context.Background(),
		"SELECT driver_registration FROM trips WHERE external_id='T-100'").Scan(&driver); err != nil {
		t.Fatalf("select: %v", err)
	}
	if driver == nil || *driver != "12345" {
		t.Fatalf("driver = %v, want 12345", driver)
	}
}

// SYNC-06: concurrent upserts of one new external_id leave one row; one creates.
func TestRepoUpsertConcurrentSameID(t *testing.T) {
	pool := newPool(t)
	repo := repository.NewTrips(pool)
	v := validTrip(time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC))

	const workers = 20
	outcomes := make([]repository.UpsertOutcome, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			got, err := repo.Upsert(context.Background(), v)
			if err != nil {
				t.Errorf("worker %d: %v", i, err)
				return
			}
			outcomes[i] = got
		}(i)
	}
	wg.Wait()

	created := 0
	for _, o := range outcomes {
		switch o {
		case repository.OutcomeCreated:
			created++
		case repository.OutcomeUnchanged:
		default:
			t.Fatalf("unexpected outcome %q", o)
		}
	}
	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM trips").Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 1 || created != 1 {
		t.Fatalf("rows=%d created=%d, want 1 and 1", n, created)
	}
}
