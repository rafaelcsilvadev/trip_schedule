package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"trip_schedule/internal/apperr"
	"trip_schedule/internal/service"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Allocator assigns a driver and a vehicle to a trip.
type Allocator interface {
	Allocate(ctx context.Context, tripID, driverRegistration, vehiclePrefix string) (service.AllocateResult, error)
}

// Allocate serves POST /trips/{id}/allocate.
type Allocate struct{ svc Allocator }

// NewAllocate returns the allocate handler backed by svc.
func NewAllocate(svc Allocator) *Allocate { return &Allocate{svc: svc} }

// Register adds the allocate route to mux.
func (h *Allocate) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /trips/{id}/allocate", h.post)
}

func (h *Allocate) post(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !uuidPattern.MatchString(id) {
		WriteError(w, apperr.New(apperr.ErrBadRequest, "invalid_trip_id", "trip id must be a UUID"))
		return
	}

	var req struct {
		DriverRegistration string `json:"driver_registration"`
		VehiclePrefix      string `json:"vehicle_prefix"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, apperr.New(apperr.ErrBadRequest, "invalid_json", "request body is not valid JSON"))
		return
	}
	driver, vehicle := strings.TrimSpace(req.DriverRegistration), strings.TrimSpace(req.VehiclePrefix)
	if driver == "" || vehicle == "" {
		WriteError(w, apperr.New(apperr.ErrBadRequest, "invalid_allocation",
			"driver_registration and vehicle_prefix are required"))
		return
	}

	res, err := h.svc.Allocate(r.Context(), id, driver, vehicle)
	if err != nil {
		WriteError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(res)
}
