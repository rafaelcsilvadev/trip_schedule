package domain_test

import (
	"testing"
	"time"

	"trip_schedule/internal/domain"
)

const rest = 8 * time.Hour

var base = time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)

func span(id string, depOffset, arrOffset time.Duration) domain.Slot {
	return domain.Slot{
		ID:         id,
		ExternalID: "EXT-" + id,
		Departure:  base.Add(depOffset),
		Arrival:    base.Add(arrOffset),
		Status:     domain.StatusScheduled,
	}
}

func reasons(cs []domain.Conflict) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Reason)
	}
	return out
}

func TestDriverConflicts(t *testing.T) {
	target := span("T", 0, 4*time.Hour) // 12:00 -> 16:00
	tests := []struct {
		name   string
		other  domain.Slot
		reason string // empty: no conflict
	}{
		{"overlap", span("A", 2*time.Hour, 6*time.Hour), domain.ReasonDriverOverlap},
		{"contained", span("A", time.Hour, 2*time.Hour), domain.ReasonDriverOverlap},
		{"rest 7h59 after arrival", span("A", 4*time.Hour+7*time.Hour+59*time.Minute, 20*time.Hour), domain.ReasonDriverRest},
		{"rest 8h00 after arrival allowed", span("A", 4*time.Hour+8*time.Hour, 20*time.Hour), ""},
		{"rest 7h59 before departure", span("A", -12*time.Hour, -7*time.Hour-59*time.Minute), domain.ReasonDriverRest},
		{"rest 8h00 before departure allowed", span("A", -12*time.Hour, -8*time.Hour), ""},
		{"touching is rest violation", span("A", 4*time.Hour, 6*time.Hour), domain.ReasonDriverRest},
		{"far away", span("A", 48*time.Hour, 52*time.Hour), ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := domain.DriverConflicts(target, []domain.Slot{tc.other}, rest)
			if tc.reason == "" {
				if len(got) != 0 {
					t.Fatalf("want no conflict, got %v", got)
				}
				return
			}
			if len(got) != 1 || got[0].Reason != tc.reason {
				t.Fatalf("want one %s, got %v", tc.reason, reasons(got))
			}
			if got[0].ID != "A" || got[0].ExternalID != "EXT-A" {
				t.Errorf("conflict identifies %q/%q, want A/EXT-A", got[0].ID, got[0].ExternalID)
			}
			if !got[0].Departure.Equal(tc.other.Departure) || !got[0].Arrival.Equal(tc.other.Arrival) {
				t.Errorf("conflict times = %v-%v, want the other trip's", got[0].Departure, got[0].Arrival)
			}
		})
	}
}

func TestVehicleConflicts(t *testing.T) {
	target := span("T", 0, 4*time.Hour)
	tests := []struct {
		name  string
		other domain.Slot
		want  bool
	}{
		{"overlap", span("A", 2*time.Hour, 6*time.Hour), true},
		{"contained", span("A", time.Hour, 2*time.Hour), true},
		{"departs at instant target arrives", span("A", 4*time.Hour, 8*time.Hour), false},
		{"arrives at instant target departs", span("A", -4*time.Hour, 0), false},
		{"1 minute overlap", span("A", 4*time.Hour-time.Minute, 8*time.Hour), true},
		{"short gap is fine for vehicle", span("A", 5*time.Hour, 8*time.Hour), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := domain.VehicleConflicts(target, []domain.Slot{tc.other})
			if tc.want {
				if len(got) != 1 || got[0].Reason != domain.ReasonVehicleOverlap {
					t.Fatalf("want one vehicle_overlap, got %v", reasons(got))
				}
				return
			}
			if len(got) != 0 {
				t.Fatalf("want no conflict, got %v", reasons(got))
			}
		})
	}
}

func TestConflictsIgnoreCancelledAndSelf(t *testing.T) {
	target := span("T", 0, 4*time.Hour)
	cancelled := span("C", time.Hour, 3*time.Hour)
	cancelled.Status = domain.StatusCancelled
	self := span("T", time.Hour, 3*time.Hour)

	others := []domain.Slot{cancelled, self}
	if got := domain.DriverConflicts(target, others, rest); len(got) != 0 {
		t.Errorf("driver: want none, got %v", reasons(got))
	}
	if got := domain.VehicleConflicts(target, others); len(got) != 0 {
		t.Errorf("vehicle: want none, got %v", reasons(got))
	}
}

func TestDriverConflictsListsAll(t *testing.T) {
	target := span("T", 0, 4*time.Hour)
	others := []domain.Slot{
		span("A", time.Hour, 2*time.Hour),
		span("B", 5*time.Hour, 6*time.Hour),
		span("C", 100*time.Hour, 101*time.Hour),
	}
	got := domain.DriverConflicts(target, others, rest)
	want := []string{domain.ReasonDriverOverlap, domain.ReasonDriverRest}
	if len(got) != 2 || got[0].Reason != want[0] || got[1].Reason != want[1] {
		t.Fatalf("reasons = %v, want %v", reasons(got), want)
	}
}
