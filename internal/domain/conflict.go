package domain

import "time"

// Conflict reasons returned to the dispatcher.
const (
	ReasonDriverOverlap  = "driver_overlap"
	ReasonDriverRest     = "driver_rest"
	ReasonVehicleOverlap = "vehicle_overlap"
)

// Slot is the time window of a trip already assigned to a driver or vehicle.
type Slot struct {
	ID         string
	ExternalID string
	Departure  time.Time
	Arrival    time.Time
	Status     string
}

// Conflict is one trip that blocks an allocation, with the reason.
type Conflict struct {
	ID         string    `json:"id"`
	ExternalID string    `json:"external_id"`
	Departure  time.Time `json:"departure"`
	Arrival    time.Time `json:"arrival"`
	Reason     string    `json:"reason"`
}

func newConflict(s Slot, reason string) Conflict {
	return Conflict{ID: s.ID, ExternalID: s.ExternalID, Departure: s.Departure, Arrival: s.Arrival, Reason: reason}
}

// considered reports whether other can conflict with target: it must be
// scheduled and not be the target itself.
func considered(target, other Slot) bool {
	return other.Status == StatusScheduled && other.ID != target.ID
}

func overlaps(a, b Slot) bool {
	return b.Departure.Before(a.Arrival) && a.Departure.Before(b.Arrival)
}

// DriverConflicts returns the driver's other trips that overlap target or leave
// less than minRest between them (either order). A gap of exactly minRest is
// allowed. Cancelled trips and target itself are ignored.
func DriverConflicts(target Slot, others []Slot, minRest time.Duration) []Conflict {
	var out []Conflict
	for _, o := range others {
		if !considered(target, o) {
			continue
		}
		switch {
		case overlaps(target, o):
			out = append(out, newConflict(o, ReasonDriverOverlap))
		case target.Departure.Sub(o.Arrival) < minRest && o.Departure.Sub(target.Arrival) < minRest:
			out = append(out, newConflict(o, ReasonDriverRest))
		}
	}
	return out
}

// VehicleConflicts returns the vehicle's other trips that overlap target.
// Touching at one instant is allowed. Cancelled trips and target itself are
// ignored.
func VehicleConflicts(target Slot, others []Slot) []Conflict {
	var out []Conflict
	for _, o := range others {
		if considered(target, o) && overlaps(target, o) {
			out = append(out, newConflict(o, ReasonVehicleOverlap))
		}
	}
	return out
}
