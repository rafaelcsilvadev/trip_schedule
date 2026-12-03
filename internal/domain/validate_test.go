package domain_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"trip_schedule/internal/domain"
)

func refData(t *testing.T) domain.RefData {
	t.Helper()
	return domain.RefData{
		Garages: map[string]bool{"GAR01": true, "GAR02": true},
		Terminals: map[string]*time.Location{
			"CBA": loadZone(t, "America/Cuiaba"),
			"GYN": loadZone(t, "America/Sao_Paulo"),
		},
	}
}

func validItem() domain.SyncTrip {
	return domain.SyncTrip{
		ExternalID:  "TRIP-001",
		GarageCode:  "GAR01",
		LineCode:    "L100",
		Origin:      "CBA",
		Destination: "GYN",
		Departure:   "2026-03-10T20:00:00",
		Arrival:     "2026-03-11T06:00:00",
		Status:      "scheduled",
		UpdatedAt:   "2026-03-01T10:00:00Z",
	}
}

func TestValidateTrip_Valid(t *testing.T) {
	got, errs := domain.ValidateTrip(validItem(), refData(t))
	if len(errs) != 0 {
		t.Fatalf("want no errors, got %v", errs)
	}
	// 20:00 at UTC-4 is 00:00 UTC next day; 06:00 at UTC-3 is 09:00 UTC.
	if want := time.Date(2026, 3, 11, 0, 0, 0, 0, time.UTC); !got.Departure.Equal(want) {
		t.Errorf("departure = %v, want %v", got.Departure, want)
	}
	if want := time.Date(2026, 3, 11, 9, 0, 0, 0, time.UTC); !got.Arrival.Equal(want) {
		t.Errorf("arrival = %v, want %v", got.Arrival, want)
	}
	if want := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC); !got.UpdatedAt.Equal(want) {
		t.Errorf("updated_at = %v, want %v", got.UpdatedAt, want)
	}
	if got.ExternalID != "TRIP-001" || got.Status != "scheduled" {
		t.Errorf("unexpected fields: %+v", got)
	}
}

func TestValidateTrip_Rules(t *testing.T) {
	tests := []struct {
		name      string
		rule      string
		mutate    func(*domain.SyncTrip)
		wantField string
	}{
		// SYNC-13: required fields, missing or blank.
		{"external_id blank", "SYNC-13", func(i *domain.SyncTrip) { i.ExternalID = "   " }, "external_id"},
		{"garage_code blank", "SYNC-13", func(i *domain.SyncTrip) { i.GarageCode = "" }, "garage_code"},
		{"line_code blank", "SYNC-13", func(i *domain.SyncTrip) { i.LineCode = "" }, "line_code"},
		{"origin blank", "SYNC-13", func(i *domain.SyncTrip) { i.Origin = "" }, "origin"},
		{"destination blank", "SYNC-13", func(i *domain.SyncTrip) { i.Destination = "" }, "destination"},
		{"departure blank", "SYNC-13", func(i *domain.SyncTrip) { i.Departure = "" }, "departure"},
		{"arrival blank", "SYNC-13", func(i *domain.SyncTrip) { i.Arrival = "" }, "arrival"},
		{"status blank", "SYNC-13", func(i *domain.SyncTrip) { i.Status = "" }, "status"},
		{"updated_at blank", "SYNC-13", func(i *domain.SyncTrip) { i.UpdatedAt = "" }, "updated_at"},

		// SYNC-14: limits and terminal format.
		{"external_id over 12", "SYNC-14", func(i *domain.SyncTrip) { i.ExternalID = strings.Repeat("A", 13) }, "external_id"},
		{"line_code over 6", "SYNC-14", func(i *domain.SyncTrip) { i.LineCode = "ABCDEFG" }, "line_code"},
		{"garage_code over 6", "SYNC-14", func(i *domain.SyncTrip) { i.GarageCode = "GAR0001" }, "garage_code"},
		{"origin with 2 letters", "SYNC-14", func(i *domain.SyncTrip) { i.Origin = "CB" }, "origin"},
		{"origin with 4 letters", "SYNC-14", func(i *domain.SyncTrip) { i.Origin = "CBAA" }, "origin"},
		{"destination with digit", "SYNC-14", func(i *domain.SyncTrip) { i.Destination = "G1N" }, "destination"},

		// SYNC-15: reference data.
		{"unknown garage", "SYNC-15", func(i *domain.SyncTrip) { i.GarageCode = "GAR99" }, "garage_code"},
		{"unknown origin", "SYNC-15", func(i *domain.SyncTrip) { i.Origin = "XXX" }, "origin"},
		{"unknown destination", "SYNC-15", func(i *domain.SyncTrip) { i.Destination = "YYY" }, "destination"},

		// SYNC-16: status enum.
		{"status not in enum", "SYNC-16", func(i *domain.SyncTrip) { i.Status = "done" }, "status"},

		// SYNC-17: naive local time format.
		{"departure with Z", "SYNC-17", func(i *domain.SyncTrip) { i.Departure = "2026-03-10T20:00:00Z" }, "departure"},
		{"departure with offset", "SYNC-17", func(i *domain.SyncTrip) { i.Departure = "2026-03-10T20:00:00-04:00" }, "departure"},
		{"departure garbage", "SYNC-17", func(i *domain.SyncTrip) { i.Departure = "tomorrow" }, "departure"},
		{"arrival with offset", "SYNC-17", func(i *domain.SyncTrip) { i.Arrival = "2026-03-11T06:00:00+00:00" }, "arrival"},
		{"arrival missing seconds", "SYNC-17", func(i *domain.SyncTrip) { i.Arrival = "2026-03-11T06:00" }, "arrival"},

		// SYNC-18: arrival instant after departure instant.
		{"arrival equals departure instant", "SYNC-18", func(i *domain.SyncTrip) {
			i.Departure = "2026-03-10T20:00:00" // 00:00 UTC on the 11th
			i.Arrival = "2026-03-10T21:00:00"   // GYN UTC-3 -> 00:00 UTC on the 11th
		}, "arrival"},
		{"arrival before departure", "SYNC-18", func(i *domain.SyncTrip) { i.Arrival = "2026-03-10T10:00:00" }, "arrival"},

		// SYNC-19: origin differs from destination.
		{"origin equals destination", "SYNC-19", func(i *domain.SyncTrip) { i.Destination = "CBA" }, "destination"},

		// SYNC-20: updated_at is RFC 3339.
		{"updated_at without offset", "SYNC-20", func(i *domain.SyncTrip) { i.UpdatedAt = "2026-03-01T10:00:00" }, "updated_at"},
		{"updated_at garbage", "SYNC-20", func(i *domain.SyncTrip) { i.UpdatedAt = "yesterday" }, "updated_at"},
	}

	for _, tc := range tests {
		t.Run(tc.rule+" "+tc.name, func(t *testing.T) {
			item := validItem()
			tc.mutate(&item)
			_, errs := domain.ValidateTrip(item, refData(t))
			if len(errs) != 1 {
				t.Fatalf("want exactly 1 error, got %v", errs)
			}
			if errs[0].Field != tc.wantField {
				t.Errorf("field = %q, want %q", errs[0].Field, tc.wantField)
			}
			if errs[0].Message == "" {
				t.Error("message is empty")
			}
		})
	}
}

func TestValidateTrip_ReturnsEveryFieldError(t *testing.T) {
	item := validItem()
	item.ExternalID = ""
	item.GarageCode = "GAR99"
	item.Status = "done"
	item.Departure = "bad"
	item.UpdatedAt = "bad"

	_, errs := domain.ValidateTrip(item, refData(t))

	var fields []string
	for _, e := range errs {
		fields = append(fields, e.Field)
	}
	want := []string{"external_id", "garage_code", "departure", "status", "updated_at"}
	if !reflect.DeepEqual(fields, want) {
		t.Errorf("error fields = %v, want %v", fields, want)
	}
}

func TestValidateTrip_AcceptsCancelledStatus(t *testing.T) {
	item := validItem()
	item.Status = "cancelled"
	got, errs := domain.ValidateTrip(item, refData(t))
	if len(errs) != 0 {
		t.Fatalf("want no errors, got %v", errs)
	}
	if got.Status != "cancelled" {
		t.Errorf("status = %q, want cancelled", got.Status)
	}
}
