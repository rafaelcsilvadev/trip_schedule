package tests

import (
	"net/http"
	"net/http/httptest"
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

// The health route stays on the shared table.
func TestAppMuxServesHealthz(t *testing.T) {
	pool := newPool(t)
	srv := httptest.NewServer(app.NewMux(pool, 8*time.Hour))
	t.Cleanup(srv.Close)

	resp, err := http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
}
