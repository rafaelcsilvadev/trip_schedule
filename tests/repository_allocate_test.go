package tests

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"trip_schedule/internal/repository"
)

var allocBase = time.Date(2026, 3, 10, 8, 0, 0, 0, time.UTC)

// insertTrip inserts a trip row directly and returns its id.
func insertTrip(t *testing.T, pool *pgxpool.Pool, ext, status string, dep, arr time.Time, driver, vehicle *string) string {
	t.Helper()
	var id string
	err := pool.QueryRow(context.Background(), `
INSERT INTO trips (external_id, garage_code, line_code, origin, destination, departure, arrival, status, updated_at, driver_registration, vehicle_prefix)
VALUES ($1, 'GAR01', 'L1', 'BSB', 'GYN', $2, $3, $4, $5, $6, $7) RETURNING id`,
		ext, dep, arr, status, allocBase, driver, vehicle).Scan(&id)
	if err != nil {
		t.Fatalf("insert trip %s: %v", ext, err)
	}
	return id
}

func strp(s string) *string { return &s }

func begin(t *testing.T, pool *pgxpool.Pool) pgx.Tx {
	t.Helper()
	tx, err := pool.Begin(context.Background())
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	return tx
}

// isLocked reports whether a row is locked by another transaction (NOWAIT fails with 55P03).
func isLocked(t *testing.T, pool *pgxpool.Pool, table, keyCol, key string) bool {
	t.Helper()
	tx := begin(t, pool)
	defer tx.Rollback(context.Background())
	var one int
	err := tx.QueryRow(context.Background(),
		"SELECT 1 FROM "+table+" WHERE "+keyCol+"=$1 FOR UPDATE NOWAIT", key).Scan(&one)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "55P03" {
		return true
	}
	if err != nil {
		t.Fatalf("nowait probe on %s: %v", table, err)
	}
	return false
}

// CONC-01: Lock takes trip, then driver, then vehicle.
func TestRepoAllocLockOrderTripThenDriverThenVehicle(t *testing.T) {
	pool := newPool(t)
	id := insertTrip(t, pool, "T-1", "scheduled", allocBase, allocBase.Add(2*time.Hour), nil, nil)

	// Another transaction holds the driver: Lock must already own the trip while it waits.
	holder := begin(t, pool)
	if _, err := holder.Exec(context.Background(), "SELECT 1 FROM drivers WHERE registration='12345' FOR UPDATE"); err != nil {
		t.Fatalf("hold driver: %v", err)
	}
	tx := begin(t, pool)
	done := make(chan error, 1)
	go func() {
		_, err := repository.NewAllocations(tx).Lock(context.Background(), id, "12345", "40512")
		done <- err
	}()
	time.Sleep(300 * time.Millisecond)
	select {
	case err := <-done:
		t.Fatalf("Lock returned while driver was held: %v", err)
	default:
	}
	if !isLocked(t, pool, "trips", "id::text", id) {
		t.Fatal("trip must be locked before waiting on the driver")
	}
	if isLocked(t, pool, "vehicles", "prefix", "40512") {
		t.Fatal("vehicle must not be locked before the driver")
	}
	holder.Rollback(context.Background())
	if err := <-done; err != nil {
		t.Fatalf("Lock: %v", err)
	}
	if !isLocked(t, pool, "vehicles", "prefix", "40512") {
		t.Fatal("vehicle must be locked after Lock returns")
	}
	tx.Rollback(context.Background())

	// Another transaction holds the vehicle: Lock must already own the driver.
	holder = begin(t, pool)
	if _, err := holder.Exec(context.Background(), "SELECT 1 FROM vehicles WHERE prefix='40512' FOR UPDATE"); err != nil {
		t.Fatalf("hold vehicle: %v", err)
	}
	tx = begin(t, pool)
	go func() {
		_, err := repository.NewAllocations(tx).Lock(context.Background(), id, "12345", "40512")
		done <- err
	}()
	time.Sleep(300 * time.Millisecond)
	if !isLocked(t, pool, "drivers", "registration", "12345") {
		t.Fatal("driver must be locked before waiting on the vehicle")
	}
	holder.Rollback(context.Background())
	if err := <-done; err != nil {
		t.Fatalf("Lock: %v", err)
	}
}

// Lock reports the first missing row in lock order and returns the state the service decides on.
func TestRepoAllocLockReportsMissingRowsAndState(t *testing.T) {
	pool := newPool(t)
	id := insertTrip(t, pool, "T-1", "cancelled", allocBase, allocBase.Add(time.Hour), nil, nil)
	ctx := context.Background()

	tx := begin(t, pool)
	if _, err := repository.NewAllocations(tx).Lock(ctx, "00000000-0000-0000-0000-000000000000", "99999", "99999"); !errors.Is(err, repository.ErrTripNotFound) {
		t.Fatalf("missing trip err = %v, want ErrTripNotFound", err)
	}
	tx.Rollback(ctx)

	tx = begin(t, pool)
	if _, err := repository.NewAllocations(tx).Lock(ctx, id, "99999", "99999"); !errors.Is(err, repository.ErrDriverNotFound) {
		t.Fatalf("missing driver err = %v, want ErrDriverNotFound", err)
	}
	tx.Rollback(ctx)

	tx = begin(t, pool)
	if _, err := repository.NewAllocations(tx).Lock(ctx, id, "12345", "99999"); !errors.Is(err, repository.ErrVehicleNotFound) {
		t.Fatalf("missing vehicle err = %v, want ErrVehicleNotFound", err)
	}
	tx.Rollback(ctx)

	tx = begin(t, pool)
	got, err := repository.NewAllocations(tx).Lock(ctx, id, "22345", "40512")
	if err != nil {
		t.Fatalf("Lock: %v", err)
	}
	if got.Trip.Status != "cancelled" || got.Trip.GarageCode != "GAR01" || got.DriverGarage != "GAR02" || got.VehicleGarage != "GAR01" {
		t.Fatalf("locked = %+v, want cancelled GAR01 trip, driver GAR02, vehicle GAR01", got)
	}
}

// CONC-01 and ALLOC-02..06: candidates are scheduled trips of the driver or vehicle, excluding the trip itself.
func TestRepoAllocCandidatesOnlyScheduledExcludingSelf(t *testing.T) {
	pool := newPool(t)
	ctx := context.Background()
	h := time.Hour
	dep, arr := allocBase.Add(10*h), allocBase.Add(12*h) // target window

	self := insertTrip(t, pool, "SELF", "scheduled", dep, arr, strp("12345"), strp("40512"))
	overlap := insertTrip(t, pool, "OVERLAP", "scheduled", dep.Add(h), arr.Add(h), strp("12345"), strp("40512"))
	insertTrip(t, pool, "CANCELLED", "cancelled", dep.Add(h), arr.Add(h), nil, nil)
	insertTrip(t, pool, "OTHERDRV", "scheduled", dep.Add(h), arr.Add(h), strp("12346"), strp("40513"))
	rest := insertTrip(t, pool, "REST", "scheduled", arr.Add(2*h), arr.Add(3*h), strp("12345"), strp("40514"))    // 2h after target arrival
	farAway := insertTrip(t, pool, "FAR", "scheduled", arr.Add(9*h), arr.Add(10*h), strp("12345"), strp("40515")) // beyond 8h rest
	touching := insertTrip(t, pool, "TOUCH", "scheduled", arr, arr.Add(h), strp("12345"), strp("40513"))          // departs when target arrives
	_ = farAway

	tx := begin(t, pool)
	repo := repository.NewAllocations(tx)

	drv, err := repo.DriverCandidates(ctx, "12345", self, dep, arr, 8*h)
	if err != nil {
		t.Fatalf("DriverCandidates: %v", err)
	}
	gotIDs := map[string]bool{}
	for _, s := range drv {
		gotIDs[s.ID] = true
		if s.Status != "scheduled" {
			t.Fatalf("candidate %s status = %q, want scheduled", s.ExternalID, s.Status)
		}
	}
	want := map[string]bool{overlap: true, rest: true, touching: true}
	if len(gotIDs) != len(want) {
		t.Fatalf("driver candidates = %v, want %v (no self, cancelled, other driver, or trip beyond rest)", gotIDs, want)
	}
	for id := range want {
		if !gotIDs[id] {
			t.Fatalf("driver candidates missing %s: %v", id, gotIDs)
		}
	}

	veh, err := repo.VehicleCandidates(ctx, "40512", self, dep, arr)
	if err != nil {
		t.Fatalf("VehicleCandidates: %v", err)
	}
	if len(veh) != 1 || veh[0].ID != overlap || veh[0].ExternalID != "OVERLAP" || !veh[0].Departure.Equal(dep.Add(h)) || !veh[0].Arrival.Equal(arr.Add(h)) {
		t.Fatalf("vehicle candidates = %+v, want only OVERLAP with its window", veh)
	}
}

// ALLOC-09: rollback leaves the previous allocation intact.
func TestRepoAllocRollbackKeepsPreviousAllocation(t *testing.T) {
	pool := newPool(t)
	ctx := context.Background()
	id := insertTrip(t, pool, "T-1", "scheduled", allocBase, allocBase.Add(2*time.Hour), strp("12345"), strp("40512"))

	tx := begin(t, pool)
	repo := repository.NewAllocations(tx)
	if _, err := repo.Lock(ctx, id, "12346", "40513"); err != nil {
		t.Fatalf("Lock: %v", err)
	}
	if err := repo.Assign(ctx, id, "12346", "40513"); err != nil {
		t.Fatalf("Assign: %v", err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatalf("rollback: %v", err)
	}

	var driver, vehicle string
	if err := pool.QueryRow(ctx, "SELECT driver_registration, vehicle_prefix FROM trips WHERE id=$1", id).Scan(&driver, &vehicle); err != nil {
		t.Fatalf("select: %v", err)
	}
	if driver != "12345" || vehicle != "40512" {
		t.Fatalf("allocation = %s/%s, want 12345/40512", driver, vehicle)
	}
}

// ALLOC-01: Assign writes driver and vehicle once the transaction commits.
func TestRepoAllocAssignCommits(t *testing.T) {
	pool := newPool(t)
	ctx := context.Background()
	id := insertTrip(t, pool, "T-1", "scheduled", allocBase, allocBase.Add(2*time.Hour), nil, nil)

	tx := begin(t, pool)
	repo := repository.NewAllocations(tx)
	if _, err := repo.Lock(ctx, id, "12345", "40512"); err != nil {
		t.Fatalf("Lock: %v", err)
	}
	if err := repo.Assign(ctx, id, "12345", "40512"); err != nil {
		t.Fatalf("Assign: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}
	var driver, vehicle string
	if err := pool.QueryRow(ctx, "SELECT driver_registration, vehicle_prefix FROM trips WHERE id=$1", id).Scan(&driver, &vehicle); err != nil {
		t.Fatalf("select: %v", err)
	}
	if driver != "12345" || vehicle != "40512" {
		t.Fatalf("allocation = %s/%s, want 12345/40512", driver, vehicle)
	}
}
