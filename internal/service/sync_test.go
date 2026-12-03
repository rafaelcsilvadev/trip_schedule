package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"trip_schedule/internal/domain"
	"trip_schedule/internal/repository"
	"trip_schedule/internal/service"
)

// fakeStore records transactions and answers upserts by external_id.
type fakeStore struct {
	ref      domain.RefData
	refErr   error
	outcomes map[string]repository.UpsertOutcome
	failIDs  map[string]bool
	txCount  int
	upserted []string
}

func (f *fakeStore) RefData(context.Context) (domain.RefData, error) { return f.ref, f.refErr }

func (f *fakeStore) InTx(ctx context.Context, fn func(service.TripUpserter) error) error {
	f.txCount++
	return fn(f)
}

func (f *fakeStore) Upsert(_ context.Context, v domain.ValidTrip) (repository.UpsertOutcome, error) {
	f.upserted = append(f.upserted, v.ExternalID)
	if f.failIDs[v.ExternalID] {
		return "", errors.New("connection refused")
	}
	return f.outcomes[v.ExternalID], nil
}

func newStore() *fakeStore {
	cba, _ := time.LoadLocation("America/Cuiaba")
	gyn, _ := time.LoadLocation("America/Sao_Paulo")
	return &fakeStore{
		ref: domain.RefData{
			Garages:   map[string]bool{"G1": true},
			Terminals: map[string]*time.Location{"CBA": cba, "GYN": gyn},
		},
		outcomes: map[string]repository.UpsertOutcome{},
		failIDs:  map[string]bool{},
	}
}

func trip(id string) domain.SyncTrip {
	return domain.SyncTrip{
		ExternalID: id, GarageCode: "G1", LineCode: "L1",
		Origin: "CBA", Destination: "GYN",
		Departure: "2026-12-03T20:00:00", Arrival: "2026-12-04T06:00:00",
		Status: "scheduled", UpdatedAt: "2026-12-03T10:00:00Z",
	}
}

// SYNC-09, SYNC-11: valid items are processed, counts add up to received.
func TestSyncSummaryCountsAddUpToReceived(t *testing.T) {
	st := newStore()
	st.outcomes["A"] = repository.OutcomeCreated
	st.outcomes["B"] = repository.OutcomeUpdated
	st.outcomes["C"] = repository.OutcomeUnchanged
	st.outcomes["D"] = repository.OutcomeStale
	bad := trip("E")
	bad.Origin = "XXX"

	res, err := service.NewSync(st).Sync(context.Background(),
		[]domain.SyncTrip{trip("A"), trip("B"), trip("C"), trip("D"), bad})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}

	want := service.Summary{Received: 5, Created: 1, Updated: 1, Unchanged: 1, Stale: 1, Failed: 1}
	if res.Summary != want {
		t.Errorf("summary = %+v, want %+v", res.Summary, want)
	}
	s := res.Summary
	if s.Created+s.Updated+s.Unchanged+s.Stale+s.Failed != s.Received {
		t.Errorf("counts do not add up to received: %+v", s)
	}
}

// SYNC-09: each valid item runs in its own transaction; invalid items open none.
func TestSyncOneTransactionPerValidItem(t *testing.T) {
	st := newStore()
	bad := trip("E")
	bad.Status = "bogus"

	_, err := service.NewSync(st).Sync(context.Background(),
		[]domain.SyncTrip{trip("A"), bad, trip("B")})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if st.txCount != 2 {
		t.Errorf("transactions = %d, want 2", st.txCount)
	}
}

// SYNC-10: failed validation reports index, external_id and field errors.
func TestSyncValidationFailureShape(t *testing.T) {
	st := newStore()
	st.outcomes["A"] = repository.OutcomeCreated
	bad := trip("E")
	bad.Origin = "XXX"

	res, err := service.NewSync(st).Sync(context.Background(), []domain.SyncTrip{trip("A"), bad})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}

	got := res.Results[1]
	if got.Index != 1 || got.ExternalID != "E" || got.Outcome != "failed" {
		t.Errorf("result = %+v, want index 1, external_id E, outcome failed", got)
	}
	if len(got.Errors) != 1 || got.Errors[0].Field != "origin" {
		t.Errorf("errors = %+v, want one error on origin", got.Errors)
	}
	if res.Results[0].Index != 0 || res.Results[0].Outcome != "created" {
		t.Errorf("result[0] = %+v, want index 0 created", res.Results[0])
	}
}

// Edge case: database error on one item yields failed "internal error" and the batch continues.
func TestSyncDatabaseErrorFailsOnlyThatItem(t *testing.T) {
	st := newStore()
	st.failIDs["A"] = true
	st.outcomes["B"] = repository.OutcomeCreated

	res, err := service.NewSync(st).Sync(context.Background(), []domain.SyncTrip{trip("A"), trip("B")})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}

	a := res.Results[0]
	if a.Outcome != "failed" || len(a.Errors) != 1 || a.Errors[0].Message != "internal error" {
		t.Errorf("result[0] = %+v, want failed with message internal error", a)
	}
	if res.Results[1].Outcome != "created" {
		t.Errorf("result[1].Outcome = %q, want created", res.Results[1].Outcome)
	}
	want := service.Summary{Received: 2, Created: 1, Failed: 1}
	if res.Summary != want {
		t.Errorf("summary = %+v, want %+v", res.Summary, want)
	}
}

// Reference data unavailable: nothing can be validated, so the call errors.
func TestSyncRefDataErrorFailsCall(t *testing.T) {
	st := newStore()
	st.refErr = errors.New("db down")

	if _, err := service.NewSync(st).Sync(context.Background(), []domain.SyncTrip{trip("A")}); err == nil {
		t.Fatal("Sync error = nil, want error")
	}
}
