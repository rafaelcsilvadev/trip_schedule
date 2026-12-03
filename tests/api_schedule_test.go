package tests

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"trip_schedule/internal/handler"
	"trip_schedule/internal/repository"
	"trip_schedule/internal/service"
)

type scheduleResponse struct {
	Garage string         `json:"garage"`
	Date   string         `json:"date"`
	Trips  []scheduleTrip `json:"trips"`
}

type scheduleTrip struct {
	ID                  string `json:"id"`
	ExternalID          string `json:"external_id"`
	LineCode            string `json:"line_code"`
	Origin              string `json:"origin"`
	Destination         string `json:"destination"`
	Departure           string `json:"departure"`
	Arrival             string `json:"arrival"`
	OriginTimezone      string `json:"origin_timezone"`
	DestinationTimezone string `json:"destination_timezone"`
	Status              string `json:"status"`
	Allocation          *struct {
		Driver struct {
			Registration string `json:"registration"`
			Name         string `json:"name"`
		} `json:"driver"`
		Vehicle struct {
			Prefix string `json:"prefix"`
		} `json:"vehicle"`
	} `json:"allocation"`
}

func newScheduleServer(t *testing.T) (*httptest.Server, *pgxpool.Pool) {
	t.Helper()
	pool := newPool(t)
	mux := http.NewServeMux()
	handler.NewSchedule(service.NewSchedule(repository.NewSchedule(pool))).Register(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, pool
}

func getSchedule(t *testing.T, srv *httptest.Server, garage, query string) (int, []byte) {
	t.Helper()
	url := srv.URL + "/garages/" + garage + "/daily-schedule"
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
	return resp.StatusCode, raw
}

func decodeSchedule(t *testing.T, srv *httptest.Server, garage, date string) scheduleResponse {
	t.Helper()
	status, raw := getSchedule(t, srv, garage, "date="+date)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", status, raw)
	}
	var got scheduleResponse
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return got
}

func externalIDs(trips []scheduleTrip) []string {
	ids := []string{}
	for _, tr := range trips {
		ids = append(ids, tr.ExternalID)
	}
	return ids
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// SCHED-01, SCHED-09, SCHED-08: only the garage's trips of the date come back; the envelope echoes garage and date.
func TestAPIScheduleFiltersByDateAndGarage(t *testing.T) {
	srv, pool := newScheduleServer(t)
	d := func(day, hour int) time.Time { return time.Date(2026, 3, day, hour, 0, 0, 0, time.UTC) }
	seedScheduleTrip(t, pool, seedTrip{externalID: "TODAY", garage: "GAR01", origin: "BSB", destination: "GYN", status: "scheduled", departure: d(10, 13), arrival: d(10, 15)})
	seedScheduleTrip(t, pool, seedTrip{externalID: "YESTERDAY", garage: "GAR01", origin: "BSB", destination: "GYN", status: "scheduled", departure: d(9, 13), arrival: d(9, 15)})
	seedScheduleTrip(t, pool, seedTrip{externalID: "TOMORROW", garage: "GAR01", origin: "BSB", destination: "GYN", status: "scheduled", departure: d(11, 13), arrival: d(11, 15)})
	seedScheduleTrip(t, pool, seedTrip{externalID: "OTHER-GARAGE", garage: "GAR02", origin: "BSB", destination: "GYN", status: "scheduled", departure: d(10, 13), arrival: d(10, 15)})

	got := decodeSchedule(t, srv, "GAR01", "2026-03-10")
	if got.Garage != "GAR01" || got.Date != "2026-03-10" {
		t.Fatalf("envelope = %q %q, want GAR01 2026-03-10", got.Garage, got.Date)
	}
	if ids := externalIDs(got.Trips); !equalStrings(ids, []string{"TODAY"}) {
		t.Fatalf("trips = %v, want [TODAY]", ids)
	}
}

// SCHED-08: a day with no trips is 200 with an empty array, not null.
func TestAPIScheduleEmptyDay(t *testing.T) {
	srv, _ := newScheduleServer(t)

	status, raw := getSchedule(t, srv, "GAR01", "date=2026-03-10")
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", status, raw)
	}
	var body struct {
		Trips []json.RawMessage `json:"trips"`
	}
	if err := json.Unmarshal(raw, &body); err != nil || body.Trips == nil || len(body.Trips) != 0 {
		t.Fatalf("body = %s, want trips: []", raw)
	}
}

// SCHED-02: departure is in the origin zone, arrival in the destination zone, with both zone names.
func TestAPIScheduleShowsLocalTimesPerTerminalZone(t *testing.T) {
	srv, pool := newScheduleServer(t)
	dep := time.Date(2026, 3, 10, 11, 0, 0, 0, time.UTC) // 07:00 in Cuiaba (UTC-4)
	seedScheduleTrip(t, pool, seedTrip{externalID: "T1", garage: "GAR02", origin: "CBA", destination: "BSB", status: "scheduled",
		departure: dep, arrival: dep.Add(3 * time.Hour)}) // 14:00Z = 11:00 in Brasilia (UTC-3)

	got := decodeSchedule(t, srv, "GAR02", "2026-03-10")
	if len(got.Trips) != 1 {
		t.Fatalf("trips = %v, want 1", externalIDs(got.Trips))
	}
	tr := got.Trips[0]
	if tr.Departure != "2026-03-10T07:00:00" || tr.Arrival != "2026-03-10T11:00:00" {
		t.Fatalf("times = %s -> %s, want 2026-03-10T07:00:00 -> 2026-03-10T11:00:00", tr.Departure, tr.Arrival)
	}
	if tr.OriginTimezone != "America/Cuiaba" || tr.DestinationTimezone != "America/Sao_Paulo" {
		t.Fatalf("zones = %s, %s, want America/Cuiaba, America/Sao_Paulo", tr.OriginTimezone, tr.DestinationTimezone)
	}
	if tr.Origin != "CBA" || tr.Destination != "BSB" || tr.ExternalID != "T1" || tr.LineCode != "L100" || tr.ID == "" {
		t.Fatalf("trip = %+v, want ids and terminals filled", tr)
	}
}

// SCHED-04, SCHED-03: 23:30 in Cuiaba is already the next UTC day and crosses midnight on arrival;
// it is listed on the local departure date only.
func TestAPIScheduleLateNightTripLandsOnLocalDepartureDate(t *testing.T) {
	srv, pool := newScheduleServer(t)
	dep := time.Date(2026, 3, 11, 3, 30, 0, 0, time.UTC) // 23:30 on 2026-03-10 in Cuiaba
	seedScheduleTrip(t, pool, seedTrip{externalID: "LATE", garage: "GAR02", origin: "CBA", destination: "BSB", status: "scheduled",
		departure: dep, arrival: dep.Add(3 * time.Hour)}) // arrives 2026-03-11T03:30 Brasilia time

	onLocalDay := decodeSchedule(t, srv, "GAR02", "2026-03-10")
	if ids := externalIDs(onLocalDay.Trips); !equalStrings(ids, []string{"LATE"}) {
		t.Fatalf("2026-03-10 trips = %v, want [LATE]", ids)
	}
	if onLocalDay.Trips[0].Departure != "2026-03-10T23:30:00" || onLocalDay.Trips[0].Arrival != "2026-03-11T03:30:00" {
		t.Fatalf("times = %s -> %s, want 2026-03-10T23:30:00 -> 2026-03-11T03:30:00", onLocalDay.Trips[0].Departure, onLocalDay.Trips[0].Arrival)
	}
	for _, date := range []string{"2026-03-11", "2026-03-09"} {
		if ids := externalIDs(decodeSchedule(t, srv, "GAR02", date).Trips); len(ids) != 0 {
			t.Fatalf("%s trips = %v, want none", date, ids)
		}
	}
}

// Edge case: the day follows each trip's own origin zone, not the garage's usual zone.
func TestAPIScheduleUsesEachTripsOriginZone(t *testing.T) {
	srv, pool := newScheduleServer(t)
	dep := time.Date(2026, 3, 11, 3, 10, 0, 0, time.UTC) // 00:10 on 03-11 in Brasilia, 23:10 on 03-10 in Cuiaba
	seedScheduleTrip(t, pool, seedTrip{externalID: "FROM-BSB", garage: "GAR02", origin: "BSB", destination: "GYN", status: "scheduled", departure: dep, arrival: dep.Add(time.Hour)})
	seedScheduleTrip(t, pool, seedTrip{externalID: "FROM-CBA", garage: "GAR02", origin: "CBA", destination: "BSB", status: "scheduled", departure: dep, arrival: dep.Add(time.Hour)})

	if ids := externalIDs(decodeSchedule(t, srv, "GAR02", "2026-03-10").Trips); !equalStrings(ids, []string{"FROM-CBA"}) {
		t.Fatalf("2026-03-10 trips = %v, want [FROM-CBA]", ids)
	}
	if ids := externalIDs(decodeSchedule(t, srv, "GAR02", "2026-03-11").Trips); !equalStrings(ids, []string{"FROM-BSB"}) {
		t.Fatalf("2026-03-11 trips = %v, want [FROM-BSB]", ids)
	}
}

// SCHED-05, SCHED-06: cancelled keeps its status with null allocation; an allocated trip shows driver and vehicle.
func TestAPIScheduleShowsStatusAndAllocation(t *testing.T) {
	srv, pool := newScheduleServer(t)
	dep := time.Date(2026, 3, 10, 13, 0, 0, 0, time.UTC)
	seedScheduleTrip(t, pool, seedTrip{externalID: "A-ALLOCATED", garage: "GAR01", origin: "BSB", destination: "GYN", status: "scheduled",
		departure: dep, arrival: dep.Add(2 * time.Hour), driver: strp("12345"), vehicle: strp("40512")})
	seedScheduleTrip(t, pool, seedTrip{externalID: "B-PENDING", garage: "GAR01", origin: "BSB", destination: "GYN", status: "scheduled",
		departure: dep.Add(time.Hour), arrival: dep.Add(3 * time.Hour)})
	seedScheduleTrip(t, pool, seedTrip{externalID: "C-CANCELLED", garage: "GAR01", origin: "BSB", destination: "GYN", status: "cancelled",
		departure: dep.Add(2 * time.Hour), arrival: dep.Add(4 * time.Hour)})

	got := decodeSchedule(t, srv, "GAR01", "2026-03-10")
	if len(got.Trips) != 3 {
		t.Fatalf("trips = %v, want 3", externalIDs(got.Trips))
	}
	allocated, pending, cancelled := got.Trips[0], got.Trips[1], got.Trips[2]
	if allocated.Status != "scheduled" || allocated.Allocation == nil ||
		allocated.Allocation.Driver.Registration != "12345" || allocated.Allocation.Driver.Name != "Carlos Almeida" ||
		allocated.Allocation.Vehicle.Prefix != "40512" {
		t.Fatalf("allocated = %+v, want scheduled with 12345 Carlos Almeida 40512", allocated)
	}
	if pending.Status != "scheduled" || pending.Allocation != nil {
		t.Fatalf("pending = %+v, want scheduled with null allocation", pending)
	}
	if cancelled.Status != "cancelled" || cancelled.Allocation != nil {
		t.Fatalf("cancelled = %+v, want cancelled with null allocation", cancelled)
	}
}

// SCHED-07: ordered by departure instant, ties by external_id.
func TestAPIScheduleOrdersByDepartureThenExternalID(t *testing.T) {
	srv, pool := newScheduleServer(t)
	dep := time.Date(2026, 3, 10, 13, 0, 0, 0, time.UTC)
	for _, s := range []struct {
		ext string
		at  time.Time
	}{{"B", dep}, {"LATER", dep.Add(time.Hour)}, {"A", dep}, {"EARLIER", dep.Add(-time.Hour)}} {
		seedScheduleTrip(t, pool, seedTrip{externalID: s.ext, garage: "GAR01", origin: "BSB", destination: "GYN", status: "scheduled",
			departure: s.at, arrival: s.at.Add(time.Hour)})
	}

	got := decodeSchedule(t, srv, "GAR01", "2026-03-10")
	if ids := externalIDs(got.Trips); !equalStrings(ids, []string{"EARLIER", "A", "B", "LATER"}) {
		t.Fatalf("order = %v, want [EARLIER A B LATER]", ids)
	}
}

// SCHEDV-01: an unknown garage is 404.
func TestAPIScheduleUnknownGarage(t *testing.T) {
	srv, _ := newScheduleServer(t)

	if status, raw := getSchedule(t, srv, "NOPE", "date=2026-03-10"); status != http.StatusNotFound {
		t.Fatalf("status = %d, want 404: %s", status, raw)
	}
}

// SCHEDV-02: a missing date, a non-existent day or a non YYYY-MM-DD format is 400.
func TestAPIScheduleInvalidDate(t *testing.T) {
	srv, _ := newScheduleServer(t)

	for _, query := range []string{"", "date=", "date=2026-02-30", "date=2026-1-5", "date=20261205", "date=2026-03-10x", "date=2026-03-10T00:00:00"} {
		if status, raw := getSchedule(t, srv, "GAR01", query); status != http.StatusBadRequest {
			t.Fatalf("query %q status = %d, want 400: %s", query, status, raw)
		}
	}
}
