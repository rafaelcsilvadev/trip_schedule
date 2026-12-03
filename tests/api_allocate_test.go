package tests

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"trip_schedule/internal/handler"
	"trip_schedule/internal/service"
)

const testMinRest = 8 * time.Hour

type allocResponse struct {
	ID                 string `json:"id"`
	DriverRegistration string `json:"driver_registration"`
	VehiclePrefix      string `json:"vehicle_prefix"`
}

type allocErrorResponse struct {
	Error struct {
		Code      string `json:"code"`
		Message   string `json:"message"`
		Conflicts []struct {
			ID         string    `json:"id"`
			ExternalID string    `json:"external_id"`
			Departure  time.Time `json:"departure"`
			Arrival    time.Time `json:"arrival"`
			Reason     string    `json:"reason"`
		} `json:"conflicts"`
	} `json:"error"`
}

func newAllocateServer(t *testing.T) (*httptest.Server, *pgxpool.Pool) {
	t.Helper()
	pool := newPool(t)
	mux := http.NewServeMux()
	handler.NewAllocate(service.NewAllocate(service.NewPgAllocateStore(pool), testMinRest)).Register(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, pool
}

func postAllocate(t *testing.T, srv *httptest.Server, tripID, body string) (int, []byte) {
	t.Helper()
	resp, err := http.Post(srv.URL+"/trips/"+tripID+"/allocate", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp.StatusCode, raw
}

func pairBody(driver, vehicle string) string {
	return `{"driver_registration":"` + driver + `","vehicle_prefix":"` + vehicle + `"}`
}

func decodeAllocError(t *testing.T, raw []byte) allocErrorResponse {
	t.Helper()
	var e allocErrorResponse
	if err := json.Unmarshal(raw, &e); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return e
}

// allocationOf reads the stored pair of a trip; empty strings mean not allocated.
func allocationOf(t *testing.T, pool *pgxpool.Pool, id string) (driver, vehicle string) {
	t.Helper()
	var d, v *string
	err := pool.QueryRow(context.Background(),
		"SELECT driver_registration, vehicle_prefix FROM trips WHERE id=$1", id).Scan(&d, &v)
	if err != nil {
		t.Fatalf("select allocation: %v", err)
	}
	if d != nil {
		driver = *d
	}
	if v != nil {
		vehicle = *v
	}
	return driver, vehicle
}

func wantAllocation(t *testing.T, pool *pgxpool.Pool, id, driver, vehicle string) {
	t.Helper()
	d, v := allocationOf(t, pool, id)
	if d != driver || v != vehicle {
		t.Fatalf("stored allocation = %q/%q, want %q/%q", d, v, driver, vehicle)
	}
}

// ALLOC-01: a valid pair on a scheduled trip gives 200 with the trip and its allocation, and is stored.
func TestAPIAllocateSuccess(t *testing.T) {
	srv, pool := newAllocateServer(t)
	id := insertTrip(t, pool, "T-1", "scheduled", allocBase, allocBase.Add(2*time.Hour), nil, nil)

	status, raw := postAllocate(t, srv, id, pairBody("12345", "40512"))
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", status, raw)
	}
	var got allocResponse
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	if got != (allocResponse{ID: id, DriverRegistration: "12345", VehiclePrefix: "40512"}) {
		t.Fatalf("body = %+v, want trip %s with 12345/40512", got, id)
	}
	wantAllocation(t, pool, id, "12345", "40512")
}

// ALLOC-02: an overlapping trip of the driver gives 409 driver_overlap listing that trip; nothing is stored.
func TestAPIAllocateDriverOverlap(t *testing.T) {
	srv, pool := newAllocateServer(t)
	other := insertTrip(t, pool, "T-OTHER", "scheduled", allocBase, allocBase.Add(4*time.Hour), strp("12345"), strp("40513"))
	id := insertTrip(t, pool, "T-1", "scheduled", allocBase.Add(2*time.Hour), allocBase.Add(6*time.Hour), nil, nil)

	status, raw := postAllocate(t, srv, id, pairBody("12345", "40512"))
	if status != http.StatusConflict {
		t.Fatalf("status = %d, want 409: %s", status, raw)
	}
	e := decodeAllocError(t, raw)
	if e.Error.Code != "allocation_conflict" || len(e.Error.Conflicts) != 1 {
		t.Fatalf("error = %+v, want allocation_conflict with one conflict", e.Error)
	}
	c := e.Error.Conflicts[0]
	if c.Reason != "driver_overlap" || c.ID != other || c.ExternalID != "T-OTHER" ||
		!c.Departure.Equal(allocBase) || !c.Arrival.Equal(allocBase.Add(4*time.Hour)) {
		t.Fatalf("conflict = %+v, want driver_overlap with T-OTHER %s window", c, other)
	}
	wantAllocation(t, pool, id, "", "")
}

// ALLOC-03 and ALLOC-05: 7h59 of rest gives 409 driver_rest, exactly 8h is allowed.
func TestAPIAllocateRestBoundary(t *testing.T) {
	srv, pool := newAllocateServer(t)
	insertTrip(t, pool, "T-A", "scheduled", allocBase, allocBase.Add(2*time.Hour), strp("12345"), strp("40513"))
	arrivalA := allocBase.Add(2 * time.Hour)

	short := insertTrip(t, pool, "T-SHORT", "scheduled", arrivalA.Add(7*time.Hour+59*time.Minute), arrivalA.Add(10*time.Hour), nil, nil)
	status, raw := postAllocate(t, srv, short, pairBody("12345", "40512"))
	if status != http.StatusConflict {
		t.Fatalf("7h59 status = %d, want 409: %s", status, raw)
	}
	e := decodeAllocError(t, raw)
	if len(e.Error.Conflicts) != 1 || e.Error.Conflicts[0].Reason != "driver_rest" || e.Error.Conflicts[0].ExternalID != "T-A" {
		t.Fatalf("conflicts = %+v, want one driver_rest on T-A", e.Error.Conflicts)
	}
	wantAllocation(t, pool, short, "", "")

	exact := insertTrip(t, pool, "T-EXACT", "scheduled", arrivalA.Add(8*time.Hour), arrivalA.Add(10*time.Hour), nil, nil)
	status, raw = postAllocate(t, srv, exact, pairBody("12345", "40512"))
	if status != http.StatusOK {
		t.Fatalf("8h00 status = %d, want 200: %s", status, raw)
	}
	wantAllocation(t, pool, exact, "12345", "40512")
}

// ALLOC-04 and ALLOC-06: an overlapping trip of the vehicle gives 409 vehicle_overlap;
// departing at the instant the other arrives is allowed.
func TestAPIAllocateVehicleOverlapAndBoundary(t *testing.T) {
	srv, pool := newAllocateServer(t)
	insertTrip(t, pool, "T-A", "scheduled", allocBase, allocBase.Add(4*time.Hour), strp("12346"), strp("40512"))

	overlap := insertTrip(t, pool, "T-OVER", "scheduled", allocBase.Add(3*time.Hour), allocBase.Add(6*time.Hour), nil, nil)
	status, raw := postAllocate(t, srv, overlap, pairBody("12345", "40512"))
	if status != http.StatusConflict {
		t.Fatalf("overlap status = %d, want 409: %s", status, raw)
	}
	e := decodeAllocError(t, raw)
	if len(e.Error.Conflicts) != 1 || e.Error.Conflicts[0].Reason != "vehicle_overlap" || e.Error.Conflicts[0].ExternalID != "T-A" {
		t.Fatalf("conflicts = %+v, want one vehicle_overlap on T-A", e.Error.Conflicts)
	}
	wantAllocation(t, pool, overlap, "", "")

	touch := insertTrip(t, pool, "T-TOUCH", "scheduled", allocBase.Add(4*time.Hour), allocBase.Add(6*time.Hour), nil, nil)
	status, raw = postAllocate(t, srv, touch, pairBody("12345", "40512"))
	if status != http.StatusOK {
		t.Fatalf("touch status = %d, want 200: %s", status, raw)
	}
	wantAllocation(t, pool, touch, "12345", "40512")
}

// ALLOC-07: a cancelled trip gives 409 trip_cancelled and stores nothing.
func TestAPIAllocateCancelledTrip(t *testing.T) {
	srv, pool := newAllocateServer(t)
	id := insertTrip(t, pool, "T-1", "cancelled", allocBase, allocBase.Add(2*time.Hour), nil, nil)

	status, raw := postAllocate(t, srv, id, pairBody("12345", "40512"))
	if status != http.StatusConflict {
		t.Fatalf("status = %d, want 409: %s", status, raw)
	}
	if code := decodeAllocError(t, raw).Error.Code; code != "trip_cancelled" {
		t.Fatalf("code = %q, want trip_cancelled", code)
	}
	wantAllocation(t, pool, id, "", "")
}

// ALLOC-08: a different valid pair replaces the allocation.
func TestAPIAllocateReplace(t *testing.T) {
	srv, pool := newAllocateServer(t)
	id := insertTrip(t, pool, "T-1", "scheduled", allocBase, allocBase.Add(2*time.Hour), strp("12345"), strp("40512"))

	status, raw := postAllocate(t, srv, id, pairBody("12346", "40513"))
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", status, raw)
	}
	wantAllocation(t, pool, id, "12346", "40513")
}

// ALLOC-09: a conflicting replacement gives 409 and keeps the previous pair.
func TestAPIAllocateFailedReplaceKeepsPrevious(t *testing.T) {
	srv, pool := newAllocateServer(t)
	id := insertTrip(t, pool, "T-1", "scheduled", allocBase, allocBase.Add(2*time.Hour), strp("12345"), strp("40512"))
	insertTrip(t, pool, "T-BUSY", "scheduled", allocBase.Add(time.Hour), allocBase.Add(3*time.Hour), strp("12346"), strp("40513"))

	status, raw := postAllocate(t, srv, id, pairBody("12346", "40514"))
	if status != http.StatusConflict {
		t.Fatalf("status = %d, want 409: %s", status, raw)
	}
	wantAllocation(t, pool, id, "12345", "40512")
}

// ALLOC-10: sending the held pair again gives 200 and changes nothing.
func TestAPIAllocateSamePairIdempotent(t *testing.T) {
	srv, pool := newAllocateServer(t)
	id := insertTrip(t, pool, "T-1", "scheduled", allocBase, allocBase.Add(2*time.Hour), strp("12345"), strp("40512"))

	status, raw := postAllocate(t, srv, id, pairBody("12345", "40512"))
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", status, raw)
	}
	wantAllocation(t, pool, id, "12345", "40512")
}

// ALLOCV-01: bad JSON, or a missing or blank driver or vehicle, gives 400 with an error body.
func TestAPIAllocateBadBody(t *testing.T) {
	srv, pool := newAllocateServer(t)
	id := insertTrip(t, pool, "T-1", "scheduled", allocBase, allocBase.Add(2*time.Hour), nil, nil)

	cases := []struct{ name, body string }{
		{"invalid json", `{"driver_registration":`},
		{"empty body", ``},
		{"missing driver", `{"vehicle_prefix":"40512"}`},
		{"missing vehicle", `{"driver_registration":"12345"}`},
		{"blank driver", pairBody("  ", "40512")},
		{"blank vehicle", pairBody("12345", "")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, raw := postAllocate(t, srv, id, tc.body)
			if status != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400: %s", status, raw)
			}
			e := decodeAllocError(t, raw)
			if e.Error.Code == "" || e.Error.Message == "" {
				t.Fatalf("error = %+v, want code and message", e.Error)
			}
			wantAllocation(t, pool, id, "", "")
		})
	}
}

// ALLOCV-02 and ALLOCV-03: unknown driver or vehicle and garage mismatch give 422 with a code; nothing is stored.
func TestAPIAllocateUnprocessable(t *testing.T) {
	srv, pool := newAllocateServer(t)
	id := insertTrip(t, pool, "T-1", "scheduled", allocBase, allocBase.Add(2*time.Hour), nil, nil)

	cases := []struct{ name, driver, vehicle, code string }{
		{"unknown driver", "99999", "40512", "driver_not_found"},
		{"unknown vehicle", "12345", "99999", "vehicle_not_found"},
		{"driver from another garage", "22345", "40512", "garage_mismatch"},
		{"vehicle from another garage", "12345", "50512", "garage_mismatch"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, raw := postAllocate(t, srv, id, pairBody(tc.driver, tc.vehicle))
			if status != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422: %s", status, raw)
			}
			if code := decodeAllocError(t, raw).Error.Code; code != tc.code {
				t.Fatalf("code = %q, want %q", code, tc.code)
			}
			wantAllocation(t, pool, id, "", "")
		})
	}
}

// ALLOCV-04: a malformed trip id gives 400; a well-formed unknown id gives 404.
func TestAPIAllocateTripID(t *testing.T) {
	srv, _ := newAllocateServer(t)

	status, raw := postAllocate(t, srv, "not-a-uuid", pairBody("12345", "40512"))
	if status != http.StatusBadRequest {
		t.Fatalf("malformed id status = %d, want 400: %s", status, raw)
	}
	if e := decodeAllocError(t, raw); e.Error.Code == "" || e.Error.Message == "" {
		t.Fatalf("malformed id error = %+v, want code and message", e.Error)
	}

	status, raw = postAllocate(t, srv, "00000000-0000-0000-0000-000000000000", pairBody("12345", "40512"))
	if status != http.StatusNotFound {
		t.Fatalf("unknown id status = %d, want 404: %s", status, raw)
	}
}

// syncLocalTrip posts one trip with local wall-clock times and returns its stored id.
func syncLocalTrip(t *testing.T, srv *httptest.Server, pool *pgxpool.Pool, ext, origin, dest, dep, arr string) string {
	t.Helper()
	body := `{"trips":[{"external_id":"` + ext + `","garage_code":"GAR01","line_code":"L1020",` +
		`"origin":"` + origin + `","destination":"` + dest + `","departure":"` + dep + `","arrival":"` + arr + `",` +
		`"status":"scheduled","updated_at":"2026-03-01T00:00:00Z"}]}`
	resp, err := http.Post(srv.URL+"/sync/trips", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("sync %s: %v", ext, err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("sync %s: status %d, want 200", ext, resp.StatusCode)
	}
	var id string
	if err := pool.QueryRow(context.Background(), "SELECT id FROM trips WHERE external_id = $1", ext).Scan(&id); err != nil {
		t.Fatalf("find %s: %v", ext, err)
	}
	return id
}

// ALLOC-11: the rest gap is measured between UTC instants, so each trip's local times are
// converted with its own terminal zone (CBA is UTC-4, GYN is UTC-3 in March).
func TestAPIAllocateRestUsesUTCAcrossZones(t *testing.T) {
	cases := []struct {
		name       string
		origin     string // second trip: GYN to CBA (Independent Test) or CBA to GYN
		dest       string
		departure  string // local time at the second trip's origin
		wantStatus int
	}{
		// A arrives 10:00 GYN = 13:00Z. 17:59 GYN = 20:59Z, a 7h59 gap.
		{"GYN origin 7h59", "GYN", "CBA", "2026-03-10T17:59:00", http.StatusConflict},
		{"GYN origin 8h00", "GYN", "CBA", "2026-03-10T18:00:00", http.StatusOK},
		// 16:59 CBA = 20:59Z, a 7h59 gap. Naive local clocks would see 6h59 and 7h00.
		{"CBA origin 7h59", "CBA", "GYN", "2026-03-10T16:59:00", http.StatusConflict},
		{"CBA origin 8h00", "CBA", "GYN", "2026-03-10T17:00:00", http.StatusOK},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv, pool := newConcurrencyServer(t)
			a := syncLocalTrip(t, srv, pool, "Z-A", "CBA", "GYN", "2026-03-10T06:00:00", "2026-03-10T10:00:00")
			b := syncLocalTrip(t, srv, pool, "Z-B", c.origin, c.dest, c.departure, "2026-03-10T23:00:00")

			if status, raw := postAllocate(t, srv, a, pairBody("12345", "40512")); status != http.StatusOK {
				t.Fatalf("allocate A: status %d, want 200: %s", status, raw)
			}
			status, raw := postAllocate(t, srv, b, pairBody("12345", "40513"))
			if status != c.wantStatus {
				t.Fatalf("allocate B: status %d, want %d: %s", status, c.wantStatus, raw)
			}
			if status == http.StatusConflict {
				if got := decodeAllocError(t, raw).Error.Conflicts; len(got) != 1 || got[0].Reason != "driver_rest" {
					t.Fatalf("conflicts = %+v, want one driver_rest", got)
				}
			}
		})
	}
}
