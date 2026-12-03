package tests

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"trip_schedule/internal/handler"
	"trip_schedule/internal/repository"
	"trip_schedule/internal/service"
)

var exportClock = time.Date(2026, 3, 10, 15, 4, 5, 0, time.UTC)

func getExport(t *testing.T, srv *httptest.Server, garage, query string) (int, string, http.Header) {
	t.Helper()
	url := srv.URL + "/garages/" + garage + "/export"
	if query != "" {
		url += "?" + query
	}
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp.StatusCode, string(raw), resp.Header
}

// exportLines splits a body into lines and checks the terminator and width rules.
func exportLines(t *testing.T, body string) []string {
	t.Helper()
	if !strings.HasSuffix(body, "\n") {
		t.Fatalf("body does not end with \\n: %q", body)
	}
	lines := strings.Split(strings.TrimSuffix(body, "\n"), "\n")
	for i, l := range lines {
		if len(l) != 80 {
			t.Fatalf("line %d has %d chars, want 80: %q", i+1, len(l), l)
		}
	}
	return lines
}

func newExportEnv(t *testing.T) (*httptest.Server, func(seedTrip)) {
	t.Helper()
	pool := newPool(t)
	mux := http.NewServeMux()
	handler.NewExport(service.NewExport(repository.NewSchedule(pool), func() time.Time { return exportClock })).Register(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, func(s seedTrip) { seedScheduleTrip(t, pool, s) }
}

// EXPORT-01, 02, 03, 04, 05, 06, 07, 09, 10: header, details and footer of a mixed day, byte for byte.
func TestAPIExportMixedDay(t *testing.T) {
	srv, seed := newExportEnv(t)
	dep := time.Date(2026, 3, 10, 13, 0, 0, 0, time.UTC)
	seed(seedTrip{externalID: "B-PENDING", garage: "GAR01", origin: "BSB", destination: "GYN", status: "scheduled",
		departure: dep.Add(time.Hour), arrival: dep.Add(3 * time.Hour)})
	seed(seedTrip{externalID: "A-ALLOCATED", garage: "GAR01", origin: "BSB", destination: "GYN", status: "scheduled",
		departure: dep, arrival: dep.Add(2 * time.Hour), driver: strp("12345"), vehicle: strp("40512")})
	seed(seedTrip{externalID: "C-CANCELLED", garage: "GAR01", origin: "BSB", destination: "GYN", status: "cancelled",
		departure: dep.Add(2 * time.Hour), arrival: dep.Add(4 * time.Hour)})
	seed(seedTrip{externalID: "D-CANCELLED", garage: "GAR01", origin: "BSB", destination: "GYN", status: "cancelled",
		departure: dep.Add(3 * time.Hour), arrival: dep.Add(5 * time.Hour)})

	status, body, header := getExport(t, srv, "GAR01", "date=2026-03-10")
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", status, body)
	}
	if got := header.Get("Content-Type"); got != "text/plain; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want text/plain; charset=utf-8", got)
	}
	if got := header.Get("Content-Disposition"); got != `attachment; filename="GAR01_20260310.txt"` {
		t.Fatalf("Content-Disposition = %q, want attachment; filename=\"GAR01_20260310.txt\"", got)
	}

	pad := func(s string) string { return s + strings.Repeat(" ", 80-len(s)) }
	want := []string{
		pad("1GAR01 2026031020260310150405"),
		pad("2000001A-ALLOCATED L100  BSBGYN2026031010002026031012000001234540512 A"),
		pad("2000002B-PENDING   L100  BSBGYN20260310110020260310130000000000      P"),
		pad("2000003C-CANCELLED L100  BSBGYN20260310120020260310140000000000      C"),
		pad("2000004D-CANCELLED L100  BSBGYN20260310130020260310150000000000      C"),
		pad("9000004000002000001"),
	}
	lines := exportLines(t, body)
	if len(lines) != len(want) {
		t.Fatalf("lines = %d, want %d:\n%s", len(lines), len(want), body)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("line %d =\n%q\nwant\n%q", i+1, lines[i], want[i])
		}
	}
}

// EXPORT-08: same trips and order as the daily schedule, including the origin-local day rule.
func TestAPIExportSameTripsAsSchedule(t *testing.T) {
	pool := newPool(t)
	mux := http.NewServeMux()
	handler.NewExport(service.NewExport(repository.NewSchedule(pool), func() time.Time { return exportClock })).Register(mux)
	handler.NewSchedule(service.NewSchedule(repository.NewSchedule(pool))).Register(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	d := func(day, hour int) time.Time { return time.Date(2026, 3, day, hour, 0, 0, 0, time.UTC) }
	seedScheduleTrip(t, pool, seedTrip{externalID: "LATE", garage: "GAR02", origin: "CBA", destination: "BSB", status: "scheduled", departure: time.Date(2026, 3, 11, 3, 30, 0, 0, time.UTC), arrival: d(11, 6)})
	seedScheduleTrip(t, pool, seedTrip{externalID: "B", garage: "GAR02", origin: "CBA", destination: "BSB", status: "scheduled", departure: d(10, 14), arrival: d(10, 17)})
	seedScheduleTrip(t, pool, seedTrip{externalID: "A", garage: "GAR02", origin: "CBA", destination: "BSB", status: "scheduled", departure: d(10, 14), arrival: d(10, 17)})
	seedScheduleTrip(t, pool, seedTrip{externalID: "NEXT-DAY", garage: "GAR02", origin: "CBA", destination: "BSB", status: "scheduled", departure: d(11, 14), arrival: d(11, 17)})
	seedScheduleTrip(t, pool, seedTrip{externalID: "OTHER-GARAGE", garage: "GAR01", origin: "BSB", destination: "GYN", status: "scheduled", departure: d(10, 14), arrival: d(10, 17)})

	schedule := decodeSchedule(t, srv, "GAR02", "2026-03-10")
	status, body, _ := getExport(t, srv, "GAR02", "date=2026-03-10")
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", status, body)
	}
	lines := exportLines(t, body)
	details := lines[1 : len(lines)-1]
	if len(details) != len(schedule.Trips) || len(details) != 3 {
		t.Fatalf("details = %d, schedule = %d, want 3 each", len(details), len(schedule.Trips))
	}
	for i, tr := range schedule.Trips {
		if got := strings.TrimRight(details[i][7:19], " "); got != tr.ExternalID {
			t.Fatalf("detail %d external id = %q, want %q (schedule order)", i+1, got, tr.ExternalID)
		}
	}
	if ids := externalIDs(schedule.Trips); !equalStrings(ids, []string{"A", "B", "LATE"}) {
		t.Fatalf("schedule order = %v, want [A B LATE]", ids)
	}
}

// EXPORT-05, edge case: departure in the origin zone and arrival in the destination zone, never the same zone.
func TestAPIExportCrossZoneTimes(t *testing.T) {
	srv, seed := newExportEnv(t)
	dep := time.Date(2026, 3, 11, 3, 30, 0, 0, time.UTC) // 23:30 on 03-10 in Cuiaba (UTC-4)
	seed(seedTrip{externalID: "T1", garage: "GAR02", origin: "CBA", destination: "BSB", status: "scheduled",
		departure: dep, arrival: dep.Add(3 * time.Hour)}) // 06:30Z = 03:30 on 03-11 in Brasilia (UTC-3)

	_, body, _ := getExport(t, srv, "GAR02", "date=2026-03-10")
	detail := exportLines(t, body)[1]
	if got := detail[31:43]; got != "202603102330" {
		t.Fatalf("departure = %q, want 202603102330", got)
	}
	if got := detail[43:55]; got != "202603110330" {
		t.Fatalf("arrival = %q, want 202603110330", got)
	}
}

// EXPORT-11: an empty day is a header and a footer with zero counts.
func TestAPIExportEmptyDay(t *testing.T) {
	srv, _ := newExportEnv(t)

	status, body, _ := getExport(t, srv, "GAR01", "date=2026-03-10")
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", status, body)
	}
	pad := func(s string) string { return s + strings.Repeat(" ", 80-len(s)) }
	lines := exportLines(t, body)
	if len(lines) != 2 || lines[0] != pad("1GAR01 2026031020260310150405") || lines[1] != pad("9000000000000000000") {
		t.Fatalf("lines = %q, want header and zero footer", lines)
	}
}

// assertErrorBody checks the JSON error envelope: content type and error code.
func assertErrorBody(t *testing.T, body string, header http.Header, wantCode string) {
	t.Helper()
	if got := header.Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}
	var env struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(body), &env); err != nil {
		t.Fatalf("decode error body %q: %v", body, err)
	}
	if env.Error.Code != wantCode {
		t.Fatalf("error code = %q, want %q: %s", env.Error.Code, wantCode, body)
	}
}

// EXPORTV-01: an unknown garage is 404.
func TestAPIExportUnknownGarage(t *testing.T) {
	srv, _ := newExportEnv(t)

	status, body, header := getExport(t, srv, "NOPE", "date=2026-03-10")
	if status != http.StatusNotFound {
		t.Fatalf("status = %d, want 404: %s", status, body)
	}
	assertErrorBody(t, body, header, "garage_not_found")
}

// EXPORTV-02: a missing date, a non-existent day or a non YYYY-MM-DD format is 400.
func TestAPIExportInvalidDate(t *testing.T) {
	srv, _ := newExportEnv(t)

	for _, query := range []string{"", "date=", "date=2026-02-30", "date=2026-1-5", "date=20261205"} {
		status, body, header := getExport(t, srv, "GAR01", query)
		if status != http.StatusBadRequest {
			t.Fatalf("query %q status = %d, want 400: %s", query, status, body)
		}
		assertErrorBody(t, body, header, "invalid_date")
	}
}
