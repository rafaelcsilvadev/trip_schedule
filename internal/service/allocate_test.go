package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"trip_schedule/internal/apperr"
	"trip_schedule/internal/domain"
	"trip_schedule/internal/repository"
	"trip_schedule/internal/service"
)

const minRest = 8 * time.Hour

var t0 = time.Date(2026, 12, 3, 20, 0, 0, 0, time.UTC)

// fakeAlloc is an in-memory AllocationTx: it returns canned lock data and
// candidate slots, and records what the service asked and wrote.
type fakeAlloc struct {
	locked       repository.Locked
	lockErr      error
	driverSlots  []domain.Slot
	vehicleSlots []domain.Slot
	assigned     bool
	assignedPair [2]string
	gotMinRest   time.Duration
	inTxErr      error
	rolledBack   bool
}

func (f *fakeAlloc) InTx(_ context.Context, fn func(service.AllocationTx) error) error {
	if f.inTxErr != nil {
		return f.inTxErr
	}
	err := fn(f)
	f.rolledBack = err != nil
	return err
}

func (f *fakeAlloc) Lock(context.Context, string, string, string) (repository.Locked, error) {
	return f.locked, f.lockErr
}

func (f *fakeAlloc) DriverCandidates(_ context.Context, _, _ string, _, _ time.Time, rest time.Duration) ([]domain.Slot, error) {
	f.gotMinRest = rest
	return f.driverSlots, nil
}

func (f *fakeAlloc) VehicleCandidates(context.Context, string, string, time.Time, time.Time) ([]domain.Slot, error) {
	return f.vehicleSlots, nil
}

func (f *fakeAlloc) Assign(_ context.Context, _, driver, vehicle string) error {
	f.assigned, f.assignedPair = true, [2]string{driver, vehicle}
	return nil
}

func newAlloc() *fakeAlloc {
	return &fakeAlloc{locked: repository.Locked{
		Trip: repository.TripState{
			ID: "T1", GarageCode: "G1", Status: "scheduled",
			Departure: t0, Arrival: t0.Add(10 * time.Hour),
		},
		DriverGarage: "G1", VehicleGarage: "G1",
	}}
}

func allocate(t *testing.T, f *fakeAlloc) (service.AllocateResult, error) {
	t.Helper()
	return service.NewAllocate(f, minRest).Allocate(context.Background(), "T1", "D1", "V1")
}

func slot(id string, dep, arr time.Time) domain.Slot {
	return domain.Slot{ID: id, ExternalID: "X" + id, Departure: dep, Arrival: arr, Status: "scheduled"}
}

// ALLOC-01: success stores the pair and returns it.
func TestAllocateSuccessStoresPair(t *testing.T) {
	f := newAlloc()
	res, err := allocate(t, f)
	if err != nil {
		t.Fatalf("Allocate: %v", err)
	}
	if !f.assigned || f.assignedPair != [2]string{"D1", "V1"} {
		t.Errorf("assigned = %v %v, want D1 V1", f.assigned, f.assignedPair)
	}
	if res.ID != "T1" || res.DriverRegistration != "D1" || res.VehiclePrefix != "V1" {
		t.Errorf("result = %+v, want T1 D1 V1", res)
	}
}

// ALLOC-02: driver overlap -> 409 with reason, nothing stored.
func TestAllocateDriverOverlapConflicts(t *testing.T) {
	f := newAlloc()
	f.driverSlots = []domain.Slot{slot("A", t0.Add(time.Hour), t0.Add(5*time.Hour))}
	assertConflict(t, f, "allocation_conflict", domain.ReasonDriverOverlap)
}

// ALLOC-03: gap below rest -> driver_rest.
func TestAllocateDriverRestConflicts(t *testing.T) {
	f := newAlloc()
	// other arrives 7h59 before the trip departs.
	f.driverSlots = []domain.Slot{slot("A", t0.Add(-20*time.Hour), t0.Add(-(8*time.Hour - time.Minute)))}
	assertConflict(t, f, "allocation_conflict", domain.ReasonDriverRest)
}

// ALLOC-04: vehicle overlap.
func TestAllocateVehicleOverlapConflicts(t *testing.T) {
	f := newAlloc()
	f.vehicleSlots = []domain.Slot{slot("B", t0.Add(time.Hour), t0.Add(5*time.Hour))}
	assertConflict(t, f, "allocation_conflict", domain.ReasonVehicleOverlap)
}

// ALLOC-05: gap of exactly the rest is allowed.
func TestAllocateExactRestAllowed(t *testing.T) {
	f := newAlloc()
	f.driverSlots = []domain.Slot{slot("A", t0.Add(-20*time.Hour), t0.Add(-minRest))}
	if _, err := allocate(t, f); err != nil {
		t.Fatalf("Allocate: %v, want success at exactly the rest gap", err)
	}
}

// ALLOC-06: vehicle departing the instant another arrives is allowed.
func TestAllocateVehicleTouchingAllowed(t *testing.T) {
	f := newAlloc()
	f.vehicleSlots = []domain.Slot{slot("B", t0.Add(-5*time.Hour), t0)}
	if _, err := allocate(t, f); err != nil {
		t.Fatalf("Allocate: %v, want success when trips only touch", err)
	}
}

// ALLOC-07: cancelled trip -> 409 trip_cancelled, nothing stored.
func TestAllocateCancelledTrip(t *testing.T) {
	f := newAlloc()
	f.locked.Trip.Status = "cancelled"
	_, err := allocate(t, f)
	var ce *apperr.ConflictError
	if !errors.As(err, &ce) || ce.Code != "trip_cancelled" {
		t.Fatalf("err = %v, want ConflictError trip_cancelled", err)
	}
	if f.assigned {
		t.Error("assigned a cancelled trip")
	}
}

// ALLOC-08: a different pair replaces the previous one.
func TestAllocateReplacesPreviousPair(t *testing.T) {
	f := newAlloc()
	d, v := "D0", "V0"
	f.locked.Trip.DriverRegistration, f.locked.Trip.VehiclePrefix = &d, &v
	if _, err := allocate(t, f); err != nil {
		t.Fatalf("Allocate: %v", err)
	}
	if f.assignedPair != [2]string{"D1", "V1"} {
		t.Errorf("assigned = %v, want D1 V1", f.assignedPair)
	}
}

// ALLOC-09: conflicting replacement errors out (tx rolls back) and writes nothing.
func TestAllocateConflictingReplacementKeepsOld(t *testing.T) {
	f := newAlloc()
	d, v := "D0", "V0"
	f.locked.Trip.DriverRegistration, f.locked.Trip.VehiclePrefix = &d, &v
	f.vehicleSlots = []domain.Slot{slot("B", t0.Add(time.Hour), t0.Add(2*time.Hour))}
	assertConflict(t, f, "allocation_conflict", domain.ReasonVehicleOverlap)
	if !f.rolledBack {
		t.Error("transaction not rolled back")
	}
}

// ALLOC-10: same pair again succeeds and changes nothing.
func TestAllocateSamePairIsIdempotent(t *testing.T) {
	f := newAlloc()
	d, v := "D1", "V1"
	f.locked.Trip.DriverRegistration, f.locked.Trip.VehiclePrefix = &d, &v
	res, err := allocate(t, f)
	if err != nil {
		t.Fatalf("Allocate: %v", err)
	}
	if f.assigned {
		t.Error("wrote the same pair again")
	}
	if res.DriverRegistration != "D1" || res.VehiclePrefix != "V1" {
		t.Errorf("result = %+v, want D1 V1", res)
	}
}

// ALLOC-12: the configured rest reaches the candidate query.
func TestAllocateUsesConfiguredRest(t *testing.T) {
	f := newAlloc()
	if _, err := service.NewAllocate(f, 5*time.Hour).Allocate(context.Background(), "T1", "D1", "V1"); err != nil {
		t.Fatalf("Allocate: %v", err)
	}
	if f.gotMinRest != 5*time.Hour {
		t.Errorf("min rest = %v, want 5h", f.gotMinRest)
	}
}

// ALLOC-12: the configured rest drives the conflict rule, not only the query.
// With a 12h rest, a trip arriving 10h before departure is a driver_rest conflict
// (it would be allowed under the 8h default).
func TestAllocateAppliesConfiguredRestToConflicts(t *testing.T) {
	f := newAlloc()
	f.driverSlots = []domain.Slot{slot("A", t0.Add(-20*time.Hour), t0.Add(-10*time.Hour))}
	_, err := service.NewAllocate(f, 12*time.Hour).Allocate(context.Background(), "T1", "D1", "V1")
	var ce *apperr.ConflictError
	if !errors.As(err, &ce) || ce.Code != "allocation_conflict" {
		t.Fatalf("err = %v, want ConflictError allocation_conflict", err)
	}
	list, ok := ce.Conflicts.([]domain.Conflict)
	if !ok || len(list) != 1 || list[0].Reason != domain.ReasonDriverRest {
		t.Fatalf("conflicts = %+v, want one driver_rest", ce.Conflicts)
	}
	if f.assigned {
		t.Error("stored an allocation despite conflict")
	}
}

// ALLOCV-02, ALLOCV-04: missing records map to typed errors.
func TestAllocateLookupErrors(t *testing.T) {
	cases := []struct {
		name string
		err  error
		kind error
		code string
	}{
		{"trip", repository.ErrTripNotFound, apperr.ErrNotFound, ""},
		{"driver", repository.ErrDriverNotFound, apperr.ErrUnprocessable, "driver_not_found"},
		{"vehicle", repository.ErrVehicleNotFound, apperr.ErrUnprocessable, "vehicle_not_found"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newAlloc()
			f.lockErr = c.err
			_, err := allocate(t, f)
			var ae *apperr.Error
			if !errors.Is(err, c.kind) || !errors.As(err, &ae) {
				t.Fatalf("err = %v, want kind %v", err, c.kind)
			}
			if c.code != "" && ae.Code != c.code {
				t.Errorf("code = %q, want %q", ae.Code, c.code)
			}
		})
	}
}

// ALLOCV-03: driver or vehicle in another garage -> 422 garage_mismatch.
func TestAllocateGarageMismatch(t *testing.T) {
	for _, who := range []string{"driver", "vehicle"} {
		t.Run(who, func(t *testing.T) {
			f := newAlloc()
			if who == "driver" {
				f.locked.DriverGarage = "G2"
			} else {
				f.locked.VehicleGarage = "G2"
			}
			_, err := allocate(t, f)
			var ae *apperr.Error
			if !errors.Is(err, apperr.ErrUnprocessable) || !errors.As(err, &ae) || ae.Code != "garage_mismatch" {
				t.Fatalf("err = %v, want unprocessable garage_mismatch", err)
			}
			if f.assigned {
				t.Error("assigned despite garage mismatch")
			}
		})
	}
}

// Edge case: unexpected database error passes through untyped (handler answers 500).
func TestAllocateDatabaseErrorPassesThrough(t *testing.T) {
	f := newAlloc()
	f.lockErr = errors.New("connection refused")
	_, err := allocate(t, f)
	if err == nil || errors.Is(err, apperr.ErrNotFound) || errors.Is(err, apperr.ErrUnprocessable) {
		t.Fatalf("err = %v, want untyped error", err)
	}
}

func assertConflict(t *testing.T, f *fakeAlloc, code, reason string) {
	t.Helper()
	_, err := allocate(t, f)
	var ce *apperr.ConflictError
	if !errors.As(err, &ce) || ce.Code != code {
		t.Fatalf("err = %v, want ConflictError %s", err, code)
	}
	list, ok := ce.Conflicts.([]domain.Conflict)
	if !ok || len(list) != 1 || list[0].Reason != reason {
		t.Fatalf("conflicts = %+v, want one with reason %s", ce.Conflicts, reason)
	}
	if f.assigned {
		t.Error("stored an allocation despite conflict")
	}
}
