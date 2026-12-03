package service

import (
	"context"
	"errors"
	"time"

	"trip_schedule/internal/apperr"
	"trip_schedule/internal/domain"
	"trip_schedule/internal/repository"
)

// Codes of the allocation errors exposed to the client.
const (
	CodeAllocationConflict = "allocation_conflict"
	CodeTripCancelled      = "trip_cancelled"
	CodeDriverNotFound     = "driver_not_found"
	CodeVehicleNotFound    = "vehicle_not_found"
	CodeGarageMismatch     = "garage_mismatch"
)

// AllocationTx is what the allocate service needs from one open transaction.
type AllocationTx interface {
	Lock(ctx context.Context, tripID, driverRegistration, vehiclePrefix string) (repository.Locked, error)
	DriverCandidates(ctx context.Context, registration, tripID string, departure, arrival time.Time, minRest time.Duration) ([]domain.Slot, error)
	VehicleCandidates(ctx context.Context, prefix, tripID string, departure, arrival time.Time) ([]domain.Slot, error)
	Assign(ctx context.Context, tripID, driverRegistration, vehiclePrefix string) error
}

// AllocateStore opens the transaction an allocation runs in.
type AllocateStore interface {
	// InTx runs fn in one transaction; an error from fn rolls it back.
	InTx(ctx context.Context, fn func(AllocationTx) error) error
}

// AllocateResult is the trip and the pair it holds after the call.
type AllocateResult struct {
	ID                 string `json:"id"`
	DriverRegistration string `json:"driver_registration"`
	VehiclePrefix      string `json:"vehicle_prefix"`
}

// Allocate assigns a driver and a vehicle to a trip.
type Allocate struct {
	store   AllocateStore
	minRest time.Duration
}

// NewAllocate returns an allocate service that enforces minRest between a driver's trips.
func NewAllocate(store AllocateStore, minRest time.Duration) *Allocate {
	return &Allocate{store: store, minRest: minRest}
}

// Allocate locks trip, driver and vehicle, checks the conflict rules and
// stores the pair, replacing any previous one. Any error rolls the
// transaction back, so a failed replacement keeps the old allocation.
func (s *Allocate) Allocate(ctx context.Context, tripID, driverRegistration, vehiclePrefix string) (AllocateResult, error) {
	res := AllocateResult{ID: tripID, DriverRegistration: driverRegistration, VehiclePrefix: vehiclePrefix}
	err := s.store.InTx(ctx, func(tx AllocationTx) error {
		locked, err := tx.Lock(ctx, tripID, driverRegistration, vehiclePrefix)
		if err != nil {
			return mapLockError(err)
		}
		trip := locked.Trip
		if trip.Status != domain.StatusScheduled {
			return &apperr.ConflictError{Code: CodeTripCancelled, Message: "trip is cancelled"}
		}
		if locked.DriverGarage != trip.GarageCode || locked.VehicleGarage != trip.GarageCode {
			return apperr.New(apperr.ErrUnprocessable, CodeGarageMismatch,
				"driver and vehicle must belong to the trip's garage")
		}
		if holdsPair(trip, driverRegistration, vehiclePrefix) {
			return nil
		}

		target := domain.Slot{ID: trip.ID, Departure: trip.Departure, Arrival: trip.Arrival, Status: trip.Status}
		driverSlots, err := tx.DriverCandidates(ctx, driverRegistration, trip.ID, trip.Departure, trip.Arrival, s.minRest)
		if err != nil {
			return err
		}
		vehicleSlots, err := tx.VehicleCandidates(ctx, vehiclePrefix, trip.ID, trip.Departure, trip.Arrival)
		if err != nil {
			return err
		}
		conflicts := append(domain.DriverConflicts(target, driverSlots, s.minRest),
			domain.VehicleConflicts(target, vehicleSlots)...)
		if len(conflicts) > 0 {
			return &apperr.ConflictError{Code: CodeAllocationConflict, Message: "allocation conflicts with other trips", Conflicts: conflicts}
		}
		return tx.Assign(ctx, trip.ID, driverRegistration, vehiclePrefix)
	})
	if err != nil {
		return AllocateResult{}, err
	}
	return res, nil
}

func holdsPair(t repository.TripState, driver, vehicle string) bool {
	return t.DriverRegistration != nil && *t.DriverRegistration == driver &&
		t.VehiclePrefix != nil && *t.VehiclePrefix == vehicle
}

func mapLockError(err error) error {
	switch {
	case errors.Is(err, repository.ErrTripNotFound):
		return apperr.New(apperr.ErrNotFound, "trip_not_found", "trip not found")
	case errors.Is(err, repository.ErrDriverNotFound):
		return apperr.New(apperr.ErrUnprocessable, CodeDriverNotFound, "driver not found")
	case errors.Is(err, repository.ErrVehicleNotFound):
		return apperr.New(apperr.ErrUnprocessable, CodeVehicleNotFound, "vehicle not found")
	}
	return err
}
