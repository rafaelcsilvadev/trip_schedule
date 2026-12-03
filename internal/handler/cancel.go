package handler

import (
	"context"
	"encoding/json"
	"net/http"

	"trip_schedule/internal/apperr"
	"trip_schedule/internal/service"
)

// Canceller cancels a trip.
type Canceller interface {
	Cancel(ctx context.Context, tripID string) (service.CancelResult, error)
}

// Cancel serves POST /trips/{id}/cancel.
type Cancel struct{ svc Canceller }

// NewCancel returns the cancel handler backed by svc.
func NewCancel(svc Canceller) *Cancel { return &Cancel{svc: svc} }

// Register adds the cancel route to mux.
func (h *Cancel) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /trips/{id}/cancel", h.post)
}

func (h *Cancel) post(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !uuidPattern.MatchString(id) {
		WriteError(w, apperr.New(apperr.ErrBadRequest, "invalid_trip_id", "trip id must be a UUID"))
		return
	}
	res, err := h.svc.Cancel(r.Context(), id)
	if err != nil {
		WriteError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(res)
}
