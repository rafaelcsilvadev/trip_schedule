// Package service holds the business flows: it opens transactions and orders
// locks, and leaves SQL to the repository and rules to the domain.
package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"trip_schedule/internal/domain"
	"trip_schedule/internal/repository"
)

// OutcomeFailed marks an item that was not applied; the other outcomes come
// from the repository.
const OutcomeFailed = "failed"

const internalErrorMessage = "internal error"

// TripUpserter applies one validated trip inside a transaction.
type TripUpserter interface {
	Upsert(ctx context.Context, v domain.ValidTrip) (repository.UpsertOutcome, error)
}

// SyncStore is what the sync service needs from persistence.
type SyncStore interface {
	// RefData loads the reference data used to validate a batch.
	RefData(ctx context.Context) (domain.RefData, error)
	// InTx runs fn in one transaction; an error from fn rolls it back.
	InTx(ctx context.Context, fn func(TripUpserter) error) error
}

// ItemResult is the outcome of one item of the batch.
type ItemResult struct {
	Index      int                 `json:"index"`
	ExternalID string              `json:"external_id,omitempty"`
	Outcome    string              `json:"outcome"`
	Errors     []domain.FieldError `json:"errors,omitempty"`
}

// Summary counts the outcomes; they add up to Received.
type Summary struct {
	Received  int `json:"received"`
	Created   int `json:"created"`
	Updated   int `json:"updated"`
	Unchanged int `json:"unchanged"`
	Stale     int `json:"stale"`
	Failed    int `json:"failed"`
}

// SyncResult is the response of a sync call.
type SyncResult struct {
	Summary Summary      `json:"summary"`
	Results []ItemResult `json:"results"`
}

// Sync applies batches of trips from the legacy system.
type Sync struct{ store SyncStore }

// NewSync returns a sync service backed by store.
func NewSync(store SyncStore) *Sync { return &Sync{store: store} }

// Sync validates and applies every item, each in its own transaction. An
// invalid item or a database error on one item fails only that item. The call
// itself errors only when the reference data cannot be loaded.
func (s *Sync) Sync(ctx context.Context, items []domain.SyncTrip) (SyncResult, error) {
	ref, err := s.store.RefData(ctx)
	if err != nil {
		return SyncResult{}, fmt.Errorf("load reference data: %w", err)
	}

	res := SyncResult{Results: make([]ItemResult, 0, len(items))}
	res.Summary.Received = len(items)
	for i, item := range items {
		r := s.syncItem(ctx, i, item, ref)
		res.Results = append(res.Results, r)
		res.Summary.count(r.Outcome)
	}
	return res, nil
}

func (s *Sync) syncItem(ctx context.Context, index int, item domain.SyncTrip, ref domain.RefData) ItemResult {
	r := ItemResult{Index: index, ExternalID: strings.TrimSpace(item.ExternalID)}

	valid, fieldErrs := domain.ValidateTrip(item, ref)
	if len(fieldErrs) > 0 {
		r.Outcome, r.Errors = OutcomeFailed, fieldErrs
		return r
	}

	var outcome repository.UpsertOutcome
	err := s.store.InTx(ctx, func(u TripUpserter) error {
		var err error
		outcome, err = u.Upsert(ctx, valid)
		return err
	})
	if err != nil {
		slog.Error("sync item failed", "index", index, "external_id", r.ExternalID, "error", err)
		r.Outcome = OutcomeFailed
		r.Errors = []domain.FieldError{{Message: internalErrorMessage}}
		return r
	}
	r.Outcome = string(outcome)
	return r
}

func (s *Summary) count(outcome string) {
	switch repository.UpsertOutcome(outcome) {
	case repository.OutcomeCreated:
		s.Created++
	case repository.OutcomeUpdated:
		s.Updated++
	case repository.OutcomeUnchanged:
		s.Unchanged++
	case repository.OutcomeStale:
		s.Stale++
	default:
		s.Failed++
	}
}
