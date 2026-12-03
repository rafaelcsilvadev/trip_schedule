package service

import (
	"context"
	"errors"

	"trip_schedule/internal/apperr"
	"trip_schedule/internal/repository"
)

// StatusCancelled is the status a cancelled trip reports.
const StatusCancelled = "cancelled"

// CancelStore cancels one trip atomically.
type CancelStore interface {
	Cancel(ctx context.Context, tripID string) error
}

// CancelResult is the cancelled trip.
type CancelResult struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

// Cancel frees a trip's driver and vehicle and keeps the trip.
type Cancel struct{ store CancelStore }

// NewCancel returns a cancel service backed by store.
func NewCancel(store CancelStore) *Cancel { return &Cancel{store: store} }

// Cancel cancels the trip. Cancelling a cancelled trip succeeds unchanged.
func (s *Cancel) Cancel(ctx context.Context, tripID string) (CancelResult, error) {
	if err := s.store.Cancel(ctx, tripID); err != nil {
		if errors.Is(err, repository.ErrTripNotFound) {
			return CancelResult{}, apperr.New(apperr.ErrNotFound, "trip_not_found", "trip not found")
		}
		return CancelResult{}, err
	}
	return CancelResult{ID: tripID, Status: StatusCancelled}, nil
}
