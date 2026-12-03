package domain_test

import (
	"strings"
	"testing"
	"time"

	"trip_schedule/internal/domain"
)

// pdfDetailLine is the detail example from the challenge PDF (EXPORT-02, EXPORT-05).
const pdfDetailLine = "2000001V20261201001L1020 CBAGYN2026120120002026120211000001234540512 A          "

func sampleDetail(t *testing.T) domain.ExportDetail {
	t.Helper()
	cba := loadZone(t, "America/Cuiaba")
	gyn := loadZone(t, "America/Sao_Paulo")
	dep, err := domain.ParseLocal("2026-12-01T20:00:00", cba)
	if err != nil {
		t.Fatal(err)
	}
	arr, err := domain.ParseLocal("2026-12-02T11:00:00", gyn)
	if err != nil {
		t.Fatal(err)
	}
	return domain.ExportDetail{
		Sequence:           1,
		ExternalID:         "V20261201001",
		LineCode:           "L1020",
		Origin:             "CBA",
		Destination:        "GYN",
		Departure:          dep,
		Arrival:            arr,
		OriginTZ:           cba,
		DestinationTZ:      gyn,
		DriverRegistration: "12345",
		VehiclePrefix:      "40512",
		Status:             domain.StatusScheduled,
	}
}

func TestExportDetailMatchesPDFExample(t *testing.T) {
	got := domain.ExportDetailLine(sampleDetail(t))
	if got != pdfDetailLine {
		t.Fatalf("detail line\n got: %q\nwant: %q", got, pdfDetailLine)
	}
}

func TestExportHeader(t *testing.T) {
	gen := time.Date(2026, 12, 3, 14, 5, 9, 0, time.UTC)
	got := domain.ExportHeaderLine("GAR01", "2026-01-05", gen)
	want := "1" + "GAR01 " + "20260105" + "20261203140509" + strings.Repeat(" ", 51)
	if got != want {
		t.Fatalf("header\n got: %q\nwant: %q", got, want)
	}
	if len(got) != 80 {
		t.Fatalf("header length = %d, want 80", len(got))
	}
}

func TestExportHeaderGeneratedAtIsUTC(t *testing.T) {
	cba := loadZone(t, "America/Cuiaba")
	gen := time.Date(2026, 12, 3, 23, 30, 0, 0, cba) // 03:30 UTC next day
	got := domain.ExportHeaderLine("GAR01", "2026-12-03", gen)
	if got[15:29] != "20261204033000" {
		t.Fatalf("generation time = %q, want 20261204033000", got[15:29])
	}
}

func TestExportFooter(t *testing.T) {
	got := domain.ExportFooterLine(12, 3, 4)
	want := "9" + "000012" + "000003" + "000004" + strings.Repeat(" ", 61)
	if got != want {
		t.Fatalf("footer\n got: %q\nwant: %q", got, want)
	}
	if len(got) != 80 {
		t.Fatalf("footer length = %d, want 80", len(got))
	}
}

func TestExportFooterEmptyDay(t *testing.T) {
	got := domain.ExportFooterLine(0, 0, 0)
	want := "9" + "000000000000000000" + strings.Repeat(" ", 61)
	if got != want {
		t.Fatalf("footer\n got: %q\nwant: %q", got, want)
	}
}

func TestExportDetailPadding(t *testing.T) {
	d := sampleDetail(t)
	d.Sequence = 42
	d.ExternalID = "V1"
	d.LineCode = "L1"
	d.DriverRegistration = "7"
	d.VehiclePrefix = "AB"
	got := domain.ExportDetailLine(d)
	cases := []struct {
		name     string
		from, to int // 1-based inclusive columns
		want     string
	}{
		{"sequence zero-padded left", 2, 7, "000042"},
		{"external id space-padded right", 8, 19, "V1          "},
		{"line code space-padded right", 20, 25, "L1    "},
		{"registration zero-padded left", 56, 63, "00000007"},
		{"vehicle prefix space-padded right", 64, 69, "AB    "},
	}
	for _, c := range cases {
		if s := got[c.from-1 : c.to]; s != c.want {
			t.Errorf("%s: columns %d-%d = %q, want %q", c.name, c.from, c.to, s, c.want)
		}
	}
	if len(got) != 80 {
		t.Errorf("length = %d, want 80", len(got))
	}
}

func TestExportDetailUnallocated(t *testing.T) {
	d := sampleDetail(t)
	d.DriverRegistration = ""
	d.VehiclePrefix = ""
	got := domain.ExportDetailLine(d)
	if got[55:63] != "00000000" {
		t.Errorf("registration = %q, want 00000000", got[55:63])
	}
	if got[63:69] != "      " {
		t.Errorf("vehicle prefix = %q, want six spaces", got[63:69])
	}
	if got[69] != 'P' {
		t.Errorf("status = %q, want P", got[69])
	}
}

func TestExportDetailStatus(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*domain.ExportDetail)
		want   byte
	}{
		{"scheduled with allocation is A", func(d *domain.ExportDetail) {}, 'A'},
		{"scheduled without allocation is P", func(d *domain.ExportDetail) {
			d.DriverRegistration, d.VehiclePrefix = "", ""
		}, 'P'},
		{"cancelled is C", func(d *domain.ExportDetail) {
			d.Status = domain.StatusCancelled
			d.DriverRegistration, d.VehiclePrefix = "", ""
		}, 'C'},
	}
	for _, c := range cases {
		d := sampleDetail(t)
		c.mutate(&d)
		if got := domain.ExportDetailLine(d)[69]; got != c.want {
			t.Errorf("%s: status = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestExportDetailCancelledWritesNoAllocation(t *testing.T) {
	d := sampleDetail(t)
	d.Status = domain.StatusCancelled
	d.DriverRegistration, d.VehiclePrefix = "", ""
	got := domain.ExportDetailLine(d)
	if got[55:63] != "00000000" || got[63:69] != "      " {
		t.Errorf("allocation fields = %q %q, want zeros and spaces", got[55:63], got[63:69])
	}
}

func TestExportDetailUsesEachTerminalZone(t *testing.T) {
	got := domain.ExportDetailLine(sampleDetail(t))
	// Departure 20:00 CBA (UTC-4) and arrival 11:00 GYN (UTC-3): each in its own zone.
	if got[31:43] != "202612012000" {
		t.Errorf("departure = %q, want 202612012000", got[31:43])
	}
	if got[43:55] != "202612021100" {
		t.Errorf("arrival = %q, want 202612021100", got[43:55])
	}
}

func TestExportLinesAreAlways80Chars(t *testing.T) {
	cancelled := sampleDetail(t)
	cancelled.Status = domain.StatusCancelled
	cancelled.DriverRegistration, cancelled.VehiclePrefix = "", ""
	pending := sampleDetail(t)
	pending.DriverRegistration, pending.VehiclePrefix = "", ""
	maxed := sampleDetail(t)
	maxed.Sequence = 999999
	maxed.ExternalID = "ABCDEFGHIJKL"
	maxed.LineCode = "LINE01"
	maxed.DriverRegistration = "12345678"
	maxed.VehiclePrefix = "ABCDEF"

	for name, d := range map[string]domain.ExportDetail{
		"allocated": sampleDetail(t), "cancelled": cancelled, "pending": pending, "full width": maxed,
	} {
		if n := len(domain.ExportDetailLine(d)); n != 80 {
			t.Errorf("%s detail length = %d, want 80", name, n)
		}
	}
}
