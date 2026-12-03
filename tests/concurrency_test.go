package tests

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"trip_schedule/internal/handler"
	"trip_schedule/internal/service"
)

// newConcurrencyServer wires sync, allocate and cancel on one database.
func newConcurrencyServer(t *testing.T) (*httptest.Server, *pgxpool.Pool) {
	t.Helper()
	pool := newPool(t)
	mux := http.NewServeMux()
	handler.NewSync(service.NewSync(service.NewPgSyncStore(pool))).Register(mux)
	handler.NewAllocate(service.NewAllocate(service.NewPgAllocateStore(pool), testMinRest)).Register(mux)
	handler.NewCancel(service.NewCancel(service.NewPgCancelStore(pool))).Register(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, pool
}

// call posts body and returns the status. It never calls t.Fatal, so goroutines may use it.
func call(url, body string) (int, error) {
	resp, err := http.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, nil
}

type outcome struct {
	status int
	err    error
}

// race starts every fn at the same moment and collects the results in order.
func race(fns ...func() (int, error)) []outcome {
	out := make([]outcome, len(fns))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, fn := range fns {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			s, err := fn()
			out[i] = outcome{s, err}
		}()
	}
	close(start)
	wg.Wait()
	return out
}

func allocCall(srv *httptest.Server, tripID, driver, vehicle string) func() (int, error) {
	return func() (int, error) {
		return call(srv.URL+"/trips/"+tripID+"/allocate", pairBody(driver, vehicle))
	}
}

// raceWhileHeld locks one row from a side transaction, then races fns. Every request must block on
// that row, so a missing row lock shows up as requests finishing while it is still held.
// It releases the row and returns the outcomes.
func raceWhileHeld(t *testing.T, pool *pgxpool.Pool, holdSQL, missingMsg string, fns ...func() (int, error)) []outcome {
	t.Helper()
	ctx := context.Background()
	hold, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin hold: %v", err)
	}
	defer hold.Rollback(ctx)
	if _, err := hold.Exec(ctx, holdSQL); err != nil {
		t.Fatalf("hold row: %v", err)
	}
	done := make(chan []outcome, 1)
	go func() { done <- race(fns...) }()
	select {
	case <-done:
		t.Fatal(missingMsg)
	case <-time.After(500 * time.Millisecond):
	}
	if err := hold.Commit(ctx); err != nil {
		t.Fatalf("release row: %v", err)
	}
	return <-done
}

// CONC-03: 20 dispatchers allocate the same driver to 20 overlapping trips at once.
// Exactly one gets 200, the other 19 get 409, and only the winner stores the driver.
func TestConcSameDriverOverlappingTripsOneWinner(t *testing.T) {
	srv, pool := newConcurrencyServer(t)
	vehicles := []string{"40512", "40513", "40514", "40515"}
	const n = 20
	ids := make([]string, n)
	fns := make([]func() (int, error), n)
	for i := range n {
		ids[i] = insertTrip(t, pool, fmt.Sprintf("T-%d", i), "scheduled", allocBase, allocBase.Add(2*time.Hour), nil, nil)
		fns[i] = allocCall(srv, ids[i], "12345", vehicles[i%len(vehicles)])
	}

	outs := raceWhileHeld(t, pool, "SELECT 1 FROM drivers WHERE registration = '12345' FOR UPDATE",
		"allocations finished while the driver row was locked: driver lock is missing", fns...)
	wins, conflicts := 0, 0
	for i, o := range outs {
		switch {
		case o.err != nil:
			t.Fatalf("request %d: %v", i, o.err)
		case o.status == http.StatusOK:
			wins++
		case o.status == http.StatusConflict:
			conflicts++
		default:
			t.Fatalf("request %d: status %d, want 200 or 409", i, o.status)
		}
	}
	if wins != 1 || conflicts != n-1 {
		t.Fatalf("200s = %d, 409s = %d, want 1 and %d", wins, conflicts, n-1)
	}

	var stored int
	if err := pool.QueryRow(context.Background(),
		"SELECT count(*) FROM trips WHERE driver_registration = '12345'").Scan(&stored); err != nil {
		t.Fatalf("count allocated: %v", err)
	}
	if stored != 1 {
		t.Fatalf("trips stored with driver 12345 = %d, want 1", stored)
	}
}

// CONC-02: 4 dispatchers allocate 4 different drivers to 4 overlapping trips with one shared vehicle.
// Exactly one gets 200, the other 3 get 409, and only the winner stores the vehicle.
func TestConcSameVehicleOverlappingTripsOneWinner(t *testing.T) {
	srv, pool := newConcurrencyServer(t)
	drivers := []string{"12345", "12346", "12347", "12348"}
	fns := make([]func() (int, error), len(drivers))
	for i, d := range drivers {
		id := insertTrip(t, pool, fmt.Sprintf("V-%d", i), "scheduled", allocBase, allocBase.Add(2*time.Hour), nil, nil)
		fns[i] = allocCall(srv, id, d, "40512")
	}

	ctx := context.Background()
	outs := raceWhileHeld(t, pool, "SELECT 1 FROM vehicles WHERE prefix = '40512' FOR UPDATE",
		"allocations finished while the vehicle row was locked: vehicle lock is missing", fns...)

	wins, conflicts := 0, 0
	for i, o := range outs {
		switch {
		case o.err != nil:
			t.Fatalf("request %d: %v", i, o.err)
		case o.status == http.StatusOK:
			wins++
		case o.status == http.StatusConflict:
			conflicts++
		default:
			t.Fatalf("request %d: status %d, want 200 or 409", i, o.status)
		}
	}
	if wins != 1 || conflicts != len(drivers)-1 {
		t.Fatalf("200s = %d, 409s = %d, want 1 and %d", wins, conflicts, len(drivers)-1)
	}

	var stored int
	if err := pool.QueryRow(ctx,
		"SELECT count(*) FROM trips WHERE vehicle_prefix = '40512'").Scan(&stored); err != nil {
		t.Fatalf("count allocated: %v", err)
	}
	if stored != 1 {
		t.Fatalf("trips stored with vehicle 40512 = %d, want 1", stored)
	}
}

// CONC-05: allocations that cross drivers and vehicles finish without deadlock and all succeed.
// The trips are days apart, so no rule conflicts and any failure here is a lock problem.
func TestConcCrossedPairsNoDeadlock(t *testing.T) {
	srv, pool := newConcurrencyServer(t)
	day := 24 * time.Hour

	const rounds = 15
	xs := make([]string, rounds)
	ys := make([]string, rounds)
	for i := range rounds {
		// Each trip sits on its own day so only locking, never a rule, can fail a request.
		dx := allocBase.Add(time.Duration(2*i) * day)
		dy := allocBase.Add(time.Duration(2*i+1) * day)
		xs[i] = insertTrip(t, pool, fmt.Sprintf("X-%d", i), "scheduled", dx, dx.Add(2*time.Hour), nil, nil)
		ys[i] = insertTrip(t, pool, fmt.Sprintf("Y-%d", i), "scheduled", dy, dy.Add(2*time.Hour), nil, nil)
	}

	done := make(chan []outcome, 1)
	go func() {
		var all []outcome
		for i := range rounds {
			all = append(all, race(
				allocCall(srv, xs[i], "12345", "40513"),
				allocCall(srv, ys[i], "12346", "40512"),
				allocCall(srv, xs[i], "12346", "40512"),
				allocCall(srv, ys[i], "12345", "40513"),
			)...)
		}
		done <- all
	}()

	select {
	case all := <-done:
		for i, o := range all {
			if o.err != nil || o.status != http.StatusOK {
				t.Fatalf("request %d: status %d err %v, want 200", i, o.status, o.err)
			}
		}
	case <-time.After(60 * time.Second):
		t.Fatal("allocations did not finish in 60s: deadlock")
	}
}

func syncCancelBody(ext string, updatedAt time.Time) string {
	return fmt.Sprintf(`{"trips":[{
  "external_id": %q, "garage_code": "GAR01", "line_code": "L1020",
  "origin": "BSB", "destination": "GYN",
  "departure": "2026-03-10T08:00:00", "arrival": "2026-03-10T10:00:00",
  "status": "cancelled", "updated_at": %q}]}`, ext, updatedAt.Format(time.RFC3339))
}

// CONC-06 and CANCEL-06: sync cancel, local cancel and allocate race on the same trip.
// Whatever order wins, the trip ends cancelled with no driver or vehicle, and nothing returns 5xx.
func TestConcSyncAllocateCancelLeavesNoCancelledAllocation(t *testing.T) {
	srv, pool := newConcurrencyServer(t)
	newer := allocBase.Add(24 * time.Hour)

	for round := range 30 {
		ext := fmt.Sprintf("R-%d", round)
		id := insertTrip(t, pool, ext, "scheduled", allocBase, allocBase.Add(2*time.Hour), nil, nil)

		outs := race(
			allocCall(srv, id, "12345", "40512"),
			func() (int, error) { return call(srv.URL+"/trips/"+id+"/cancel", "") },
			func() (int, error) { return call(srv.URL+"/sync/trips", syncCancelBody(ext, newer)) },
		)
		for i, o := range outs {
			if o.err != nil || o.status >= 500 {
				t.Fatalf("round %d request %d: status %d err %v, want no 5xx", round, i, o.status, o.err)
			}
		}

		if st, _ := storedStatus(t, pool, id); st != "cancelled" {
			t.Fatalf("round %d: status = %q, want cancelled", round, st)
		}
		wantAllocation(t, pool, id, "", "")
	}
}

// CONC-04: allocations on disjoint trips, drivers and vehicles never block or reject each other.
// Every trip overlaps in time, so only a lock shared between unrelated rows could fail a request.
func TestConcDisjointTriplesAllSucceed(t *testing.T) {
	srv, pool := newConcurrencyServer(t)
	drivers := []string{"12345", "12346", "12347", "12348"}
	vehicles := []string{"40512", "40513", "40514", "40515"}
	fns := make([]func() (int, error), len(drivers))
	for i := range drivers {
		id := insertTrip(t, pool, fmt.Sprintf("D-%d", i), "scheduled", allocBase, allocBase.Add(2*time.Hour), nil, nil)
		fns[i] = allocCall(srv, id, drivers[i], vehicles[i])
	}

	for i, o := range race(fns...) {
		if o.err != nil || o.status != http.StatusOK {
			t.Fatalf("request %d: status %d err %v, want 200", i, o.status, o.err)
		}
	}
}

// CONC-04: a lock held on one driver or one vehicle never blocks allocations of unrelated rows.
// The held pair's own request must still wait, which proves the lock is real and the others do not share it.
// Holding the driver and holding the vehicle (the last lock in the acquisition order) together catch a
// shared lock placed at any point of the sequence.
func TestConcHeldLockDoesNotBlockUnrelatedRows(t *testing.T) {
	cases := []struct{ name, holdSQL string }{
		{"driver held", "SELECT 1 FROM drivers WHERE registration = '12345' FOR UPDATE"},
		{"vehicle held", "SELECT 1 FROM vehicles WHERE prefix = '40512' FOR UPDATE"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv, pool := newConcurrencyServer(t)
			ctx := context.Background()
			drivers := []string{"12345", "12346", "12347", "12348"}
			vehicles := []string{"40512", "40513", "40514", "40515"}
			fns := make([]func() (int, error), len(drivers))
			for i := range drivers {
				id := insertTrip(t, pool, fmt.Sprintf("H-%d", i), "scheduled", allocBase, allocBase.Add(2*time.Hour), nil, nil)
				fns[i] = allocCall(srv, id, drivers[i], vehicles[i])
			}

			hold, err := pool.Begin(ctx)
			if err != nil {
				t.Fatalf("begin hold: %v", err)
			}
			defer hold.Rollback(ctx)
			if _, err := hold.Exec(ctx, c.holdSQL); err != nil {
				t.Fatalf("hold row: %v", err)
			}

			heldDone := make(chan outcome, 1)
			go func() {
				s, err := fns[0]()
				heldDone <- outcome{s, err}
			}()
			waitUntilBlocked(t, pool)
			others := make(chan []outcome, 1)
			go func() { others <- race(fns[1:]...) }()

			select {
			case outs := <-others:
				for i, o := range outs {
					if o.err != nil || o.status != http.StatusOK {
						t.Fatalf("unrelated request %d: status %d err %v, want 200 while another row is locked", i, o.status, o.err)
					}
				}
			case <-time.After(5 * time.Second):
				t.Fatal("unrelated allocations blocked by a lock on another row")
			}

			select {
			case <-heldDone:
				t.Fatal("request on the locked row finished while the row was held")
			case <-time.After(200 * time.Millisecond):
			}
			if err := hold.Commit(ctx); err != nil {
				t.Fatalf("release row: %v", err)
			}
			if o := <-heldDone; o.err != nil || o.status != http.StatusOK {
				t.Fatalf("held request: status %d err %v, want 200 after release", o.status, o.err)
			}
		})
	}
}

// waitUntilBlocked polls until a backend waits on a lock. Starting the unrelated requests only
// after the contended one is blocked means a lock shared by every allocation queues them behind it,
// so they miss the deadline on every run instead of only when the scheduler orders them badly.
func waitUntilBlocked(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var waiting int
		err := pool.QueryRow(context.Background(),
			"SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock'").Scan(&waiting)
		if err != nil {
			t.Fatalf("query waiting backends: %v", err)
		}
		if waiting > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the request on the locked driver never blocked on a lock")
}
