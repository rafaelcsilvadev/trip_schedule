package handler

import (
	"context"
	"encoding/json"
	"net/http"

	"trip_schedule/internal/apperr"
	"trip_schedule/internal/domain"
	"trip_schedule/internal/service"
)

// MaxSyncTrips is the largest batch accepted in one request.
const MaxSyncTrips = 1000

// Syncer applies a batch of trips.
type Syncer interface {
	Sync(ctx context.Context, items []domain.SyncTrip) (service.SyncResult, error)
}

// Sync serves POST /sync/trips.
type Sync struct{ svc Syncer }

// NewSync returns the sync handler backed by svc.
func NewSync(svc Syncer) *Sync { return &Sync{svc: svc} }

// Register adds the sync route to mux.
func (h *Sync) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /sync/trips", h.post)
}

func (h *Sync) post(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Trips []domain.SyncTrip `json:"trips"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, apperr.New(apperr.ErrBadRequest, "invalid_json", "request body is not valid JSON"))
		return
	}
	if len(req.Trips) == 0 || len(req.Trips) > MaxSyncTrips {
		WriteError(w, apperr.New(apperr.ErrBadRequest, "invalid_batch", "trips must have between 1 and 1000 items"))
		return
	}

	res, err := h.svc.Sync(r.Context(), req.Trips)
	if err != nil {
		WriteError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(res)
}
