package tests

import (
	"context"
	"encoding/json"
	"fmt"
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

const pdfTrip = `{
  "external_id": "V20261201001",
  "garage_code": "GAR01",
  "line_code": "L1020",
  "origin": "CBA",
  "destination": "GYN",
  "departure": "2026-12-01T20:00:00",
  "arrival": "2026-12-02T11:00:00",
  "status": "scheduled",
  "updated_at": "2026-11-30T14:05:00Z"
}`

type syncResponse struct {
	Summary service.Summary      `json:"summary"`
	Results []service.ItemResult `json:"results"`
}

type errorResponse struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func newSyncServer(t *testing.T) (*httptest.Server, *pgxpool.Pool) {
	t.Helper()
	pool := newPool(t)
	mux := http.NewServeMux()
	handler.NewSync(service.NewSync(service.NewPgSyncStore(pool))).Register(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, pool
}

func postSync(t *testing.T, srv *httptest.Server, body string) (int, []byte) {
	t.Helper()
	resp, err := http.Post(srv.URL+"/sync/trips", "application/json", strings.NewReader(body))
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

func decodeSync(t *testing.T, raw []byte) syncResponse {
	t.Helper()
	var got syncResponse
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return got
}

func countTrips(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM trips").Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

// SYNC-01, SYNC-05, SYNC-07, SYNC-11: the PDF payload sent twice gives
// created, then unchanged; one row; times stored as UTC instants.
func TestAPISyncPDFPayloadTwice(t *testing.T) {
	srv, pool := newSyncServer(t)
	body := `{"trips":[` + pdfTrip + `]}`

	status, raw := postSync(t, srv, body)
	if status != http.StatusOK {
		t.Fatalf("first status = %d, want 200: %s", status, raw)
	}
	first := decodeSync(t, raw)
	if first.Summary != (service.Summary{Received: 1, Created: 1}) {
		t.Fatalf("first summary = %+v, want received=1 created=1", first.Summary)
	}
	if len(first.Results) != 1 || first.Results[0].Outcome != "created" || first.Results[0].ExternalID != "V20261201001" || first.Results[0].Index != 0 {
		t.Fatalf("first results = %+v, want one created item V20261201001 at index 0", first.Results)
	}

	status, raw = postSync(t, srv, body)
	if status != http.StatusOK {
		t.Fatalf("second status = %d, want 200: %s", status, raw)
	}
	second := decodeSync(t, raw)
	if second.Summary != (service.Summary{Received: 1, Unchanged: 1}) {
		t.Fatalf("second summary = %+v, want received=1 unchanged=1", second.Summary)
	}
	if second.Results[0].Outcome != "unchanged" {
		t.Fatalf("second outcome = %q, want unchanged", second.Results[0].Outcome)
	}

	if n := countTrips(t, pool); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
	var dep, arr time.Time
	if err := pool.QueryRow(context.Background(), "SELECT departure, arrival FROM trips WHERE external_id='V20261201001'").Scan(&dep, &arr); err != nil {
		t.Fatalf("select: %v", err)
	}
	wantDep := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)  // 20:00 CBA (UTC-4)
	wantArr := time.Date(2026, 12, 2, 14, 0, 0, 0, time.UTC) // 11:00 GYN (UTC-3)
	if !dep.Equal(wantDep) || !arr.Equal(wantArr) {
		t.Fatalf("stored departure/arrival = %v / %v, want %v / %v", dep, arr, wantDep, wantArr)
	}
}

// SYNC-09, SYNC-10, SYNC-11: an invalid item fails alone with a field error,
// the others are stored, status stays 200 and the counts add up.
func TestAPISyncMixedBatch(t *testing.T) {
	srv, pool := newSyncServer(t)
	bad := strings.Replace(pdfTrip, `"V20261201001"`, `"V20261201002"`, 1)
	bad = strings.Replace(bad, `"destination": "GYN"`, `"destination": "XXX"`, 1)
	other := strings.Replace(pdfTrip, `"V20261201001"`, `"V20261201003"`, 1)
	body := `{"trips":[` + pdfTrip + `,` + bad + `,` + other + `]}`

	status, raw := postSync(t, srv, body)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", status, raw)
	}
	got := decodeSync(t, raw)
	if got.Summary != (service.Summary{Received: 3, Created: 2, Failed: 1}) {
		t.Fatalf("summary = %+v, want received=3 created=2 failed=1", got.Summary)
	}
	failed := got.Results[1]
	if failed.Outcome != "failed" || failed.Index != 1 || failed.ExternalID != "V20261201002" {
		t.Fatalf("failed item = %+v, want failed at index 1 for V20261201002", failed)
	}
	if len(failed.Errors) != 1 || failed.Errors[0].Field != "destination" || failed.Errors[0].Message == "" {
		t.Fatalf("failed errors = %+v, want one error on destination with a message", failed.Errors)
	}
	if n := countTrips(t, pool); n != 2 {
		t.Fatalf("rows = %d, want 2", n)
	}
}

// SYNC-12: bad JSON, missing, empty or oversized trips give 400 with an error
// body and write nothing.
func TestAPISyncEnvelopeErrors(t *testing.T) {
	srv, pool := newSyncServer(t)
	over := "[" + strings.TrimSuffix(strings.Repeat(pdfTrip+",", 1001), ",") + "]"

	cases := []struct {
		name, body, code string
	}{
		{"invalid json", `{"trips":[`, "invalid_json"},
		{"missing trips", `{}`, "invalid_batch"},
		{"null trips", `{"trips":null}`, "invalid_batch"},
		{"empty trips", `{"trips":[]}`, "invalid_batch"},
		{"1001 trips", `{"trips":` + over + `}`, "invalid_batch"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, raw := postSync(t, srv, tc.body)
			if status != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400: %s", status, raw)
			}
			var e errorResponse
			if err := json.Unmarshal(raw, &e); err != nil {
				t.Fatalf("decode %s: %v", raw, err)
			}
			if e.Error.Code != tc.code || e.Error.Message == "" {
				t.Fatalf("error = %+v, want code %q and a message", e.Error, tc.code)
			}
			if n := countTrips(t, pool); n != 0 {
				t.Fatalf("rows = %d, want 0", n)
			}
		})
	}
}

// SYNC-12: exactly 1000 trips is accepted.
func TestAPISyncAcceptsThousandTrips(t *testing.T) {
	srv, pool := newSyncServer(t)
	items := make([]string, 1000)
	for i := range items {
		items[i] = strings.Replace(pdfTrip, `"V20261201001"`, fmt.Sprintf(`"V%d"`, i), 1)
	}
	status, raw := postSync(t, srv, `{"trips":[`+strings.Join(items, ",")+`]}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", status, raw)
	}
	if got := decodeSync(t, raw); got.Summary.Created != 1000 || got.Summary.Received != 1000 {
		t.Fatalf("summary = %+v, want received=1000 created=1000", got.Summary)
	}
	if n := countTrips(t, pool); n != 1000 {
		t.Fatalf("rows = %d, want 1000", n)
	}
}
