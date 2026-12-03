package domain_test

import (
	"testing"
	"time"

	"trip_schedule/internal/domain"
)

func loadZone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("load zone %s: %v", name, err)
	}
	return loc
}

func TestParseLocal(t *testing.T) {
	cba := loadZone(t, "America/Cuiaba")

	tests := []struct {
		name    string
		input   string
		want    time.Time
		wantErr bool
	}{
		{"local 20:00 CBA is 00:00 UTC next day", "2026-03-10T20:00:00", time.Date(2026, 3, 11, 0, 0, 0, 0, time.UTC), false},
		{"local 08:30 CBA is 12:30 UTC same day", "2026-03-10T08:30:00", time.Date(2026, 3, 10, 12, 30, 0, 0, time.UTC), false},
		{"rejects Z suffix", "2026-03-10T20:00:00Z", time.Time{}, true},
		{"rejects positive offset", "2026-03-10T20:00:00+03:00", time.Time{}, true},
		{"rejects negative offset", "2026-03-10T20:00:00-04:00", time.Time{}, true},
		{"rejects missing seconds", "2026-03-10T20:00", time.Time{}, true},
		{"rejects date only", "2026-03-10", time.Time{}, true},
		{"rejects space separator", "2026-03-10 20:00:00", time.Time{}, true},
		{"rejects empty", "", time.Time{}, true},
		{"rejects garbage", "not-a-date", time.Time{}, true},
		{"rejects impossible date", "2026-02-30T10:00:00", time.Time{}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := domain.ParseLocal(tt.input, cba)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if !got.Equal(tt.want) {
				t.Errorf("got %s, want %s", got, tt.want)
			}
			if got.Location() != time.UTC {
				t.Errorf("location = %s, want UTC", got.Location())
			}
		})
	}
}

func TestLocalDate(t *testing.T) {
	cba := loadZone(t, "America/Cuiaba")

	tests := []struct {
		name    string
		instant time.Time
		want    string
	}{
		{"23:30 CBA stays on its local date", time.Date(2026, 3, 11, 3, 30, 0, 0, time.UTC), "2026-03-10"},
		{"00:00 UTC is previous local date in CBA", time.Date(2026, 3, 11, 0, 0, 0, 0, time.UTC), "2026-03-10"},
		{"04:00 UTC is 00:00 local, new date", time.Date(2026, 3, 11, 4, 0, 0, 0, time.UTC), "2026-03-11"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := domain.LocalDate(tt.instant, cba); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}
