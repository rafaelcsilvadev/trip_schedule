package handler

import (
	"context"
	"encoding/json"
	"net/http"

	"trip_schedule/internal/service"
)

// Scheduler lists a garage's trips for a day.
type Scheduler interface {
	Daily(ctx context.Context, garageCode, date string) (service.ScheduleResult, error)
}

// Schedule serves GET /garages/{code}/daily-schedule.
type Schedule struct{ svc Scheduler }

// NewSchedule returns the daily schedule handler backed by svc.
func NewSchedule(svc Scheduler) *Schedule { return &Schedule{svc: svc} }

// Register adds the schedule route to mux.
func (h *Schedule) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /garages/{code}/daily-schedule", h.get)
}

func (h *Schedule) get(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.Daily(r.Context(), r.PathValue("code"), r.URL.Query().Get("date"))
	if err != nil {
		WriteError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(res)
}
