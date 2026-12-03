package tests

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"trip_schedule/internal/app"
)

// ALLOC-12 wiring: the rest passed to the route table reaches the allocation rule.
// A 10h gap is allowed under the 8h default, so a 409 here proves the 12h value was used.
func TestAppMuxAppliesConfiguredMinRest(t *testing.T) {
	pool := newPool(t)
	srv := httptest.NewServer(app.NewMux(pool, 12*time.Hour))
	t.Cleanup(srv.Close)

	insertTrip(t, pool, "W-A", "scheduled", allocBase, allocBase.Add(2*time.Hour), strp("12345"), strp("40513"))
	id := insertTrip(t, pool, "W-B", "scheduled", allocBase.Add(12*time.Hour), allocBase.Add(14*time.Hour), nil, nil)

	status, raw := postAllocate(t, srv, id, pairBody("12345", "40512"))
	if status != http.StatusConflict {
		t.Fatalf("status = %d, want 409 with a 12h rest: %s", status, raw)
	}
	if got := decodeAllocError(t, raw).Error.Conflicts; len(got) != 1 || got[0].Reason != "driver_rest" {
		t.Fatalf("conflicts = %+v, want one driver_rest", got)
	}
	wantAllocation(t, pool, id, "", "")
}

// Every production route is registered: a missing one answers 404 from the default mux.
// Each case sends a request the handler accepts, so 200 proves the handler ran.
func TestAppMuxRegistersEveryRoute(t *testing.T) {
	pool := newPool(t)
	srv := httptest.NewServer(app.NewMux(pool, 8*time.Hour))
	t.Cleanup(srv.Close)
	id := insertTrip(t, pool, "R-1", "scheduled", allocBase, allocBase.Add(2*time.Hour), nil, nil)

	syncBody := `{"trips":[{"external_id":"R-SYNC","garage_code":"GAR01","line_code":"L1020",` +
		`"origin":"BSB","destination":"GYN","departure":"2026-03-10T08:00:00","arrival":"2026-03-10T10:00:00",` +
		`"status":"scheduled","updated_at":"2026-03-01T00:00:00Z"}]}`
	cases := []struct {
		name, method, path, body string
	}{
		{"sync", http.MethodPost, "/sync/trips", syncBody},
		{"allocate", http.MethodPost, "/trips/" + id + "/allocate", pairBody("12345", "40512")},
		{"cancel", http.MethodPost, "/trips/" + id + "/cancel", ""},
		{"daily schedule", http.MethodGet, "/garages/GAR01/daily-schedule?date=2026-03-10", ""},
		{"export", http.MethodGet, "/garages/GAR01/export?date=2026-03-10", ""},
		{"healthz", http.MethodGet, "/healthz", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req, err := http.NewRequest(c.method, srv.URL+c.path, strings.NewReader(c.body))
			if err != nil {
				t.Fatalf("request: %v", err)
			}
			if c.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatalf("do: %v", err)
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("%s %s: status %d, want 200", c.method, c.path, resp.StatusCode)
			}
		})
	}
}
