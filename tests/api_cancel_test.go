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

type cancelResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

func newCancelServer(t *testing.T) (*httptest.Server, *pgxpool.Pool) {
	t.Helper()
	pool := newPool(t)
	mux := http.NewServeMux()
	handler.NewAllocate(service.NewAllocate(service.NewPgAllocateStore(pool), testMinRest)).Register(mux)
	handler.NewCancel(service.NewCancel(service.NewPgCancelStore(pool))).Register(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, pool
}

func postCancel(t *testing.T, srv *httptest.Server, tripID string) (int, []byte) {
	t.Helper()
	resp, err := http.Post(srv.URL+"/trips/"+tripID+"/cancel", "application/json", strings.NewReader(""))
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

func storedStatus(t *testing.T, pool *pgxpool.Pool, id string) (string, time.Time) {
	t.Helper()
	var status string
	var updated time.Time
	if err := pool.QueryRow(context.Background(),
		"SELECT status, updated_at FROM trips WHERE id=$1", id).Scan(&status, &updated); err != nil {
		t.Fatalf("select status: %v", err)
	}
	return status, updated
}

// CANCEL-01 and CANCEL-02: cancelling a scheduled trip gives 200, clears the pair,
// keeps the row, and leaves updated_at untouched.
func TestAPICancelClearsAllocationAndKeepsTrip(t *testing.T) {
	srv, pool := newCancelServer(t)
	id := insertTrip(t, pool, "T-1", "scheduled", allocBase, allocBase.Add(2*time.Hour), strp("12345"), strp("40512"))

	status, raw := postCancel(t, srv, id)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", status, raw)
	}
	var got cancelResponse
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	if got != (cancelResponse{ID: id, Status: "cancelled"}) {
		t.Fatalf("body = %+v, want %s cancelled", got, id)
	}
	st, updated := storedStatus(t, pool, id)
	if st != "cancelled" || !updated.Equal(allocBase) {
		t.Fatalf("stored = %q updated_at %v, want cancelled and %v", st, updated, allocBase)
	}
	wantAllocation(t, pool, id, "", "")
}

// CANCEL-04: a second cancel gives 200 and changes nothing.
func TestAPICancelIsIdempotent(t *testing.T) {
	srv, pool := newCancelServer(t)
	id := insertTrip(t, pool, "T-1", "scheduled", allocBase, allocBase.Add(2*time.Hour), strp("12345"), strp("40512"))

	for i := 0; i < 2; i++ {
		if status, raw := postCancel(t, srv, id); status != http.StatusOK {
			t.Fatalf("cancel #%d status = %d, want 200: %s", i+1, status, raw)
		}
	}
	st, updated := storedStatus(t, pool, id)
	if st != "cancelled" || !updated.Equal(allocBase) {
		t.Fatalf("stored = %q updated_at %v, want cancelled and %v", st, updated, allocBase)
	}
	wantAllocation(t, pool, id, "", "")
}

// CANCEL-05: an unknown id gives 404; a malformed id gives 400.
func TestAPICancelUnknownAndInvalidID(t *testing.T) {
	srv, _ := newCancelServer(t)

	status, raw := postCancel(t, srv, "00000000-0000-0000-0000-000000000000")
	if status != http.StatusNotFound {
		t.Fatalf("unknown status = %d, want 404: %s", status, raw)
	}
	status, raw = postCancel(t, srv, "not-a-uuid")
	if status != http.StatusBadRequest {
		t.Fatalf("invalid status = %d, want 400: %s", status, raw)
	}
}

// CANCEL-03: after cancelling, the freed driver can be allocated to a trip that conflicted before.
func TestAPICancelFreesDriverAndVehicle(t *testing.T) {
	srv, pool := newCancelServer(t)
	held := insertTrip(t, pool, "T-HELD", "scheduled", allocBase, allocBase.Add(4*time.Hour), strp("12345"), strp("40512"))
	next := insertTrip(t, pool, "T-NEXT", "scheduled", allocBase.Add(2*time.Hour), allocBase.Add(6*time.Hour), nil, nil)

	if status, raw := postAllocate(t, srv, next, pairBody("12345", "40512")); status != http.StatusConflict {
		t.Fatalf("before cancel status = %d, want 409: %s", status, raw)
	}
	if status, raw := postCancel(t, srv, held); status != http.StatusOK {
		t.Fatalf("cancel status = %d, want 200: %s", status, raw)
	}
	if status, raw := postAllocate(t, srv, next, pairBody("12345", "40512")); status != http.StatusOK {
		t.Fatalf("after cancel status = %d, want 200: %s", status, raw)
	}
	wantAllocation(t, pool, next, "12345", "40512")
}
