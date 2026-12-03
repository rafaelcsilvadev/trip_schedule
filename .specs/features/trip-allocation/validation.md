# Trip Allocation and Cancellation Validation

## Validation: trip-allocation - PASS

**Date**: 2026-12-03
**Spec**: `.specs/features/trip-allocation/spec.md` (as of `0e7448d`, unchanged at HEAD)
**Diff range**: `925a79e..508f49c` (main; allocation surface: T4, T9, T14, T15, T16, T17, T18, fix commits `46f5a96`, `bf8bd48`, `0e7448d`, `37b665b`, `c8af7fd`, `d85cfb3`, `58a014f`, `42966ae`, and round-6 fix `508f49c`; `2409ba8` and `7820a92` are docs only)
**Verifier**: independent sub-agent (author ≠ verifier), extra re-verification round 6, authorized by the user after the bounded 3 rounds

The round-5 gap is closed. `508f49c` turns `TestConcHeldLockDoesNotBlockUnrelatedRows` into a two-case table (`tests/concurrency_test.go:288-291`): one case holds driver `12345`, the other holds vehicle `40512`, which is the last lock `Lock` takes. M15 (global advisory lock at the start of `Lock`), M15b (same lock between the driver and vehicle locks) and M15c (`LOCK TABLE vehicles IN SHARE ROW EXCLUSIVE MODE` before the vehicle lock) are each killed 10/10 on the target test and 3/3 on the full suite. Two more placements tried this round (M15e and M15f, before the driver lock) are also killed 10/10. The unmutated test passes 12/12, the unmutated suite passes 3/3 full runs, and the gate is green with 209 passed (207 plus the two new subtests). All 28 ACs have evidence that matches the spec outcome. No in-scope mutant survives.

## Task Completion

| Task | Status | Notes |
| ---- | ------ | ----- |
| T4 Config loader | ✅ Done | `c6eb0aa` |
| T9 Conflict rules | ✅ Done | `f6167aa` |
| T14 Allocation repository with locks | ✅ Done | `c389d7e` |
| T15 Allocate service | ✅ Done | `51f968b` |
| T16 Allocate handler | ✅ Done | `02c067c` |
| T17 Cancel service and handler | ✅ Done | `ea69dd2` |
| T18 Concurrency tests | ✅ Done | `c4121e3` |
| Round-1 fixes 1-4 | ✅ Done | `46f5a96`, `bf8bd48`, `0e7448d` |
| Round-2 Fix 1 (ALLOC-12 rule) | ✅ Done | `37b665b` |
| Round-2 Fix 2 (wiring) | ✅ Done | `d85cfb3` + `58a014f` |
| Round-2 Fix 3 (CONC-04 blocking) | ✅ Done | `c8af7fd` + `42966ae` + `508f49c`: a shared lock taken before the driver lock or before the vehicle lock is caught on every run |
| Round-3 Fix 1 (production route table) | ✅ Done | `58a014f` |
| Round-4 Fix 1 (wait until the held request blocks) | ✅ Done | `42966ae`: `tests/concurrency_test.go:318` calls `waitUntilBlocked`; M15 killed 10/10 targeted, 3/3 suite |
| Round-5 Fix 1 (hold the vehicle row too) | ✅ Done | `508f49c`: `tests/concurrency_test.go:288-291` table of driver-held and vehicle-held cases; M15b and M15c killed 10/10 targeted, 3/3 suite |

---

## Spec-Anchored Acceptance Criteria

All citations were re-read at `508f49c`. Only `tests/concurrency_test.go` changed since `42966ae` (`git diff 42966ae..508f49c --stat`: one file, +56 -46); lines before 283 are unchanged, and the CONC-04 test and `waitUntilBlocked` moved.

| Criterion | Spec-defined outcome | `file:line` + assertion | Result |
| --------- | -------------------- | ----------------------- | ------ |
| ALLOC-01 valid pair stored | 200 with `{id, driver_registration, vehicle_prefix}`, pair stored | `tests/api_allocate_test.go:117` - `got != (allocResponse{ID: id, DriverRegistration: "12345", VehiclePrefix: "40512"})`; `:120` - `wantAllocation(t, pool, id, "12345", "40512")`; production route `tests/app_test.go:48,68` - `resp.StatusCode != http.StatusOK` | ✅ PASS |
| ALLOC-02 driver overlap | 409, reason `driver_overlap`, nothing stored | `tests/api_allocate_test.go:138` - `c.Reason != "driver_overlap" \|\| c.ID != other \|\| c.ExternalID != "T-OTHER"`; `:142` - `wantAllocation(t, pool, id, "", "")` | ✅ PASS |
| ALLOC-03 rest under minimum, either order | 409 `driver_rest`, nothing stored | `tests/api_allocate_test.go:157` - `e.Error.Conflicts[0].Reason != "driver_rest"`; `:160` nothing stored; other order `internal/domain/conflict_test.go:43`, assert `:57` - `got[0].Reason != tc.reason` | ✅ PASS |
| ALLOC-04 vehicle overlap | 409 `vehicle_overlap`, nothing stored | `tests/api_allocate_test.go:182` - `e.Error.Conflicts[0].Reason != "vehicle_overlap"`; `:185` nothing stored | ✅ PASS |
| ALLOC-05 gap exactly 8h allowed | 200 | `tests/api_allocate_test.go:164` - `status != http.StatusOK`; `:167` stored; `internal/domain/conflict_test.go:42,44` both directions | ✅ PASS |
| ALLOC-06 vehicle touching allowed | 200 | `tests/api_allocate_test.go:189` - `status != http.StatusOK`; `internal/domain/conflict_test.go:79-80` | ✅ PASS |
| ALLOC-07 cancelled trip | 409 `trip_cancelled`, nothing stored | `tests/api_allocate_test.go:204` - `code != "trip_cancelled"`; `:207` | ✅ PASS |
| ALLOC-08 replace atomically | new pair stored | `tests/api_allocate_test.go:219` - `wantAllocation(t, pool, id, "12346", "40513")` | ✅ PASS |
| ALLOC-09 conflicting replacement keeps old | 409, old pair kept | `tests/api_allocate_test.go:229` - `status != http.StatusConflict`; `:232` - `wantAllocation(t, pool, id, "12345", "40512")`; `tests/repository_allocate_test.go:224` rollback | ✅ PASS |
| ALLOC-10 same pair idempotent | 200, no write | `tests/api_allocate_test.go:241` - `status != http.StatusOK`; `internal/service/allocate_test.go:182` - `if f.assigned` | ✅ PASS |
| ALLOC-11 compare UTC instants | UTC, never wall-clock | `tests/api_allocate_test.go:350-354` (CBA UTC-4 / GYN UTC-3, 7h59 → 409, 8h00 → 200), assert `:366` - `status != c.wantStatus`; `:370` - `got[0].Reason != "driver_rest"` | ✅ PASS |
| ALLOC-12 `MIN_REST_HOURS`, default 8 | env value is the rest the rule enforces | loader `internal/config/config_test.go:24-25` (default 8h, `"12"` → 12h); rule `internal/service/allocate_test.go:209` - `ce.Code != "allocation_conflict"`, `:213` - `list[0].Reason != domain.ReasonDriverRest`, `:216`; query `:196` - `f.gotMinRest != 5*time.Hour`; route table `tests/app_test.go:24` - `status != http.StatusConflict`, `:27` - `got[0].Reason != "driver_rest"`, `:30` nothing stored | ✅ PASS (`cmd/api/main.go:59` pass-through is build-gate only, see M12b) |
| CONC-01 same driver, two requests | one 200, one 409 | `tests/concurrency_test.go:114` (driver row held), `:129` - `wins != 1 \|\| conflicts != n-1`; `:138` - `stored != 1` | ✅ PASS (M4 5/5; 1/1 again in round 6) |
| CONC-02 same vehicle, two requests | one 200, others 409 | `tests/concurrency_test.go:155` (vehicle row held), `:171` - `wins != 1 \|\| conflicts != len(drivers)-1`; `:180` - `stored != 1` | ✅ PASS (M5 5/5; 1/1 again in round 6) |
| CONC-03 N-way same driver | exactly one 200 | `tests/concurrency_test.go:129`, `:138` | ✅ PASS |
| CONC-04 unrelated rows accepted, not blocked | all 200, no blocking on unrelated rows | `tests/concurrency_test.go:277` - all 200 (`TestConcDisjointTriplesAllSucceed`); table `:288-291` holds driver `12345` and vehicle `40512`; `:309` - `hold.Exec(ctx, c.holdSQL)`; `:318` - `waitUntilBlocked(t, pool)` (`:357` polls `wait_event_type = 'Lock'`); `:325` - `o.err != nil \|\| o.status != http.StatusOK`; `:329-330` 5s deadline; `:334-335` held request must still wait; `:341` held request 200 after release | ✅ PASS (M15, M15b, M15c, M15e, M15f killed 10/10 each) |
| CONC-05 opposite order, no deadlock | completes | `tests/concurrency_test.go:219` - all 200; `:223` 60s deadlock guard | ✅ PASS |
| CONC-06 sync vs allocate serialized | consistent final state | `tests/concurrency_test.go:252` no 5xx; `:257` - `st != "cancelled"`; `:260` - `wantAllocation(t, pool, id, "", "")` | ✅ PASS |
| CANCEL-01 cancel releases pair | 200 `{id, status}`, `cancelled`, pair cleared | `tests/api_cancel_test.go:74` - `got != (cancelResponse{ID: id, Status: "cancelled"})`; `:78`; `:81`; production route `tests/app_test.go:49,68` - `resp.StatusCode != http.StatusOK` | ✅ PASS (M17 3/3) |
| CANCEL-02 kept in schedule and export | queryable | `tests/api_cancel_test.go:78` row kept; `tests/api_schedule_test.go:225` - `cancelled.Status != "cancelled" \|\| cancelled.Allocation != nil`; `tests/api_export_test.go:91` `C` record | ✅ PASS |
| CANCEL-03 freed resources reusable | 200 on previously conflicting trip | `tests/api_cancel_test.go:121` 409 before; `:127` - `status != http.StatusOK`; `:130` | ✅ PASS |
| CANCEL-04 cancel twice | 200, no change | `tests/api_cancel_test.go:90`; `:95` - `st != "cancelled" \|\| !updated.Equal(allocBase)` | ✅ PASS |
| CANCEL-05 unknown id | 404 | `tests/api_cancel_test.go:106` - `status != http.StatusNotFound` | ✅ PASS |
| CANCEL-06 cancel vs allocate | never cancelled with allocation | `tests/concurrency_test.go:257-260`; DB CHECK `migrations/0001_schema.up.sql:37` | ✅ PASS |
| ALLOCV-01 bad body | 400 + error body | `tests/api_allocate_test.go:263` - `status != http.StatusBadRequest`; `:267` code and message | ✅ PASS |
| ALLOCV-02 unknown driver or vehicle | 422 `driver_not_found` / `vehicle_not_found` | `tests/api_allocate_test.go:281-282`, assert `:289`, `:292` - `code != tc.code`; `:295` nothing stored | ✅ PASS |
| ALLOCV-03 garage mismatch | 422 `garage_mismatch` | `tests/api_allocate_test.go:283-284`, assert `:292` | ✅ PASS |
| ALLOCV-04 trip id | 400 malformed, 404 unknown | `tests/api_allocate_test.go:305`, `:313` | ✅ PASS |

**Status**: ✅ 28/28 ACs have evidence whose assertion matches the spec outcome. No spec-precision gaps.

---

## Discrimination Sensor

Isolated scratch: `git worktree add --detach <scratchpad>/wt HEAD` (`508f49c`). A script applied each mutant by an exact text replacement (asserting exactly one match), ran the tests serially against the compose Postgres, and restored the scratch with `git checkout -- .` after every mutant. Full-suite runs used `go test -race -count=1 -timeout 240s ./...`; targeted runs used `-run 'TestConcHeldLockDoesNotBlockUnrelatedRows$' ./tests/`. No other test process ran against the DB at the same time. The worktree was removed with `git worktree remove --force` and pruned. `git status --porcelain` of the real tree was identical before and after (only the three modified `.specs` files: `LESSONS.md`, `features/trip-allocation/validation.md`, `lessons.json`), and `git stash` was never used (stash list empty).

This round re-ran the lock family and a regression sample at `508f49c`. M4, M5, M11, M12 and M17 below were killed again (1 full-suite run each); the run counts shown for them are from round 5.

| Mutation | File:line | Description | Runs | Killed? |
| -------- | --------- | ----------- | ---- | ------- |
| M4 | `internal/repository/allocate.go:64` | driver row `FOR UPDATE` removed | 5 | ✅ Killed 5/5 (`TestConcSameDriverOverlappingTripsOneWinner`, `TestRepoAllocLockOrderTripThenDriverThenVehicle`) |
| M5 | `internal/repository/allocate.go:73` | vehicle row `FOR UPDATE` removed | 5 | ✅ Killed 5/5 (`TestConcSameVehicleOverlappingTripsOneWinner`, `TestRepoAllocLockOrderTripThenDriverThenVehicle`) |
| M11 | `internal/service/allocate.go:85` | rule uses hardcoded `8*time.Hour` instead of `s.minRest` | 1 | ✅ Killed (`TestAllocateAppliesConfiguredRestToConflicts`, `TestAppMuxAppliesConfiguredMinRest`) |
| M12 | `internal/app/app.go:22` | allocate service wired with `8*time.Hour`, not `minRest` | 1 | ✅ Killed (`TestAppMuxAppliesConfiguredMinRest`) |
| M17 | `internal/app/app.go:23` | cancel route not registered in `NewMux` | 3 | ✅ Killed 3/3 (`TestAppMuxRegistersEveryRoute/cancel`) |
| M15 | `internal/repository/allocate.go:51` | global `pg_advisory_xact_lock(42)` at the start of `Lock`, before the trip lock | 10 targeted + 3 suite | ✅ Killed 10/10 and 3/3 (`TestConcHeldLockDoesNotBlockUnrelatedRows`, both subtests) |
| M15b | `internal/repository/allocate.go:73` | same global advisory lock, taken between the driver and vehicle locks | 10 targeted + 3 suite | ✅ Killed 10/10 and 3/3 (`.../vehicle_held`) - survived 15/15 in round 5 |
| M15c | `internal/repository/allocate.go:73` | `LOCK TABLE vehicles IN SHARE ROW EXCLUSIVE MODE` before the vehicle row lock | 10 targeted + 3 suite | ✅ Killed 10/10 and 3/3 (`.../vehicle_held`) - survived 15/15 in round 5 |
| M15e | `internal/repository/allocate.go:64` | global advisory lock between the trip and driver locks | 10 targeted | ✅ Killed 10/10 (both subtests) |
| M15f | `internal/repository/allocate.go:64` | `LOCK TABLE drivers IN SHARE ROW EXCLUSIVE MODE` before the driver row lock | 10 targeted | ✅ Killed 10/10 (both subtests) |
| M15d | `internal/repository/allocate.go:81` | global advisory lock after all three row locks | 10 targeted | ⚪ Survived - accepted (same reasoning as round 5) |
| M15g | `internal/repository/allocate.go:81` | `LOCK TABLE vehicles IN SHARE ROW EXCLUSIVE MODE` after all three row locks | 10 targeted + 3 suite | ⚪ Survived - accepted: see below |
| M12b | `cmd/api/main.go:59` | `app.NewMux(pool, 8*time.Hour)` instead of `cfg.MinRest` | 1 (round 3) | ⚪ Survived - accepted: `main` is "build gate only" in the Test Coverage Matrix (`.specs/features/api/tasks.md:28`), and `NewMux` is the tested seam |

Carried over from round 5, not re-run (no production code changed since, and the only test change is the CONC-04 test): all killed.

| Mutation | File:line | Description | Killed? |
| -------- | --------- | ----------- | ------- |
| M1 | `internal/domain/conflict.go:41` | overlap made inclusive | ✅ Killed (`TestVehicleConflicts`, `TestDriverConflicts`, `TestAllocateVehicleTouchingAllowed`) |
| M2 | `internal/domain/conflict.go:56` | rest `<` to `<=` | ✅ Killed (`TestDriverConflicts`, `TestAllocateExactRestAllowed`) |
| M3 | `internal/domain/conflict.go:56` | rest checked in one direction only | ✅ Killed (`TestAPIAllocateRestBoundary`, `TestAPIAllocateRestUsesUTCAcrossZones`, `TestAppMuxAppliesConfiguredMinRest`) |
| M6 | `internal/repository/allocate.go:64-80` | lock order trip, vehicle, driver | ✅ Killed 5/5 (`TestRepoAllocLockOrderTripThenDriverThenVehicle`) |
| M7 | `internal/service/allocate_pg.go:25` | rollback on failure removed | ✅ Killed (suite times out on leaked locks) |
| M8 | `internal/service/allocate.go:65` | cancelled-trip check removed | ✅ Killed (`TestAPIAllocateCancelledTrip`, `TestAllocateCancelledTrip`) |
| M9 | `internal/service/allocate.go:72` | same-pair no-write branch removed | ✅ Killed (`TestAllocateSamePairIsIdempotent`) |
| M10 | `internal/config/config.go:47` | `MIN_REST_HOURS` ignored | ✅ Killed (`TestLoad/reads_MIN_REST_HOURS`) |
| M13 | `internal/repository/cancel.go:25` | cancel keeps the pair | ✅ Killed (CHECK violation; `TestAPICancel*`) |
| M14 | `internal/repository/allocate.go:91` | driver window drops the rest before departure | ✅ Killed (`TestAPIAllocateRestBoundary`) |
| M16 | `internal/service/allocate.go:86` | vehicle conflicts dropped | ✅ Killed (`TestAPIAllocateVehicleOverlapAndBoundary`) |
| M18-M22 | `internal/app/app.go:19-25` | allocate, healthz (503), sync, schedule, export route mutants | ✅ Killed (`TestAppMuxRegistersEveryRoute/*`, `TestAppMuxAppliesConfiguredMinRest`) |

Why M15d and M15g are accepted: both place the shared lock after the last row lock. A request stuck on a held row never reaches it, so the lock never delays a request that waits on a held row. A request that does reach it holds all its row locks and only serializes the short candidate-query and update section, which no black-box test can tell from scheduling latency. Every placement at or before the vehicle row lock is now killed.

**Sensor depth**: P0 (data integrity and concurrency). 27 distinct mutants across rounds 1-6 (M1-M22 plus M12b, M15b-M15g). Round 6 ran 7 lock-placement mutants (10 targeted runs each), 5 regression mutants (M4, M5, M11, M12, M17: 1 full-suite run each), and M15, M15b, M15c, M15g on the full suite 3 times each.
**Result**: every in-scope mutant killed on every run (M15b and M15c now 13/13 each). 0 in-scope survivors; M12b, M15d and M15g accepted with reasons - PASS ✅.


## Code Quality

| Principle | Status |
| --------- | ------ |
| Minimum code | ✅ `508f49c` turns one test into a two-case table over the hold SQL; no new helper |
| Surgical changes | ✅ `508f49c` touches `tests/concurrency_test.go` only; no production code changed |
| No scope creep | ✅ |
| Matches patterns | ✅ Table-driven subtests, same "block first, then race" style as `raceWhileHeld` |
| Spec-anchored outcome check | ✅ All asserted values match spec outcomes |
| Per-layer Coverage Expectation | ✅ Domain rules map 1:1 to ACs; every production route is proven through `app.NewMux`; CONC-04 now discriminates a shared lock at every point up to the vehicle lock |
| Every test maps to a spec requirement | ✅ |
| Documented guidelines followed: `CLAUDE.md`, `.specs/features/api/tasks.md` | ✅ Test written apart from production code; `508f49c` is one logical change with its tests |

Notes. `waitUntilBlocked` (`tests/concurrency_test.go:351`) counts any backend waiting on a lock, not only the held request. That is sound because the tests in `tests/` run serially (no `t.Parallel`) and the held request is the only one started at that point. Its failure message (`:366`) still says "locked driver" although the vehicle case also uses it; cosmetic only.

---

## Edge Cases

- [x] Trip being allocated is ignored: `internal/domain/conflict_test.go:100-113`; `tests/repository_allocate_test.go:183-191`.
- [x] Cancelled other trip not counted: `internal/domain/conflict_test.go:107`; `tests/repository_allocate_test.go:162`.
- [x] New trip between two neighbors checks both: `internal/domain/conflict_test.go:115-127`.
- [x] Trip crossing midnight and two zones: `tests/api_allocate_test.go:350-354`; gap computed from UTC instants.
- [x] Failed transaction rolls back and releases locks: `tests/repository_allocate_test.go:216-226`; `tests/api_allocate_test.go:232`; M7 shows a leak hangs the suite.

---

## Gate Check

- **Gate command**: `go build ./... && go vet ./... && go test -race -count=1 ./...` with `TEST_DATABASE_URL=postgres://trip:trip@localhost:5432/trip_schedule?sslmode=disable` (Build gate from `.specs/features/api/tasks.md:39`).
- **Result**: exit 0. 209 passed (tests + subtests), 0 failed, 0 skipped. Packages `internal/config`, `internal/domain`, `internal/handler`, `internal/service`, `tests` pass; `cmd/api`, `internal/app`, `internal/apperr`, `internal/repository` and `migrations` have no test files.
- **Flakiness check**: `go test -race -count=3 ./...` on unmutated code gave 627 passed (3 x 209), 0 failed.
- **CONC-04 repeat**: `go test -race -count=12 -run 'TestConcHeldLockDoesNotBlockUnrelatedRows$' ./tests/` gave 36 passed (12 x parent + 2 subtests), 0 failed.
- **Concurrency repeat**: `go test -race -count=5 -run 'Conc|AppMux' ./tests/` gave 85 passed, 0 failed.
- **Test count before round-5 fix**: 207. **After**: 209. **Delta**: +2 subtests (`508f49c` splits one test into two cases). No assertion weakened: the driver case keeps every assertion of the previous test.
- **Skipped tests**: none.

---

## Fix Plans

None. The round-5 Fix 1 (hold the vehicle row too) is implemented by `508f49c` and verified: M15b and M15c are killed 10/10 on the target test and 3/3 on the full suite, M15 stays 10/10, and the test passes 12/12 on unmutated code.

---

## Requirement Traceability Update

| Requirement | Previous Status | New Status |
| ----------- | --------------- | ---------- |
| ALLOC-01 to ALLOC-12 | ✅ Verified | ✅ Verified |
| CONC-01 to CONC-03, CONC-05, CONC-06 | ✅ Verified | ✅ Verified |
| CONC-04 | ⚠️ Verified behavior; shared lock after the driver lock not caught | ✅ Verified (shared lock at any point up to the vehicle lock caught every run) |
| CANCEL-01 to CANCEL-06 | ✅ Verified | ✅ Verified |
| ALLOCV-01 to ALLOCV-04 | ✅ Verified | ✅ Verified |

`spec.md` status column was not edited in this round (the Verifier writes only this report and the lessons store).

---

## Summary

**Overall**: ✅ Ready

**Spec-anchored check**: 28/28 ACs matched the spec outcome. 0 spec-precision gaps.
**Sensor**: 0 in-scope survivors. Round 6: 7 lock-placement mutants and 5 regression mutants, all in-scope killed on every run; M12b, M15d and M15g accepted with reasons.
**Gate**: 209 passed, 0 failed, 0 skipped; unmutated suite stable over 3 full runs.

**What works**: the round-5 fix is real: both CONC-04 cases pass on unmutated code and a shared lock placed at the top of `Lock`, between trip and driver, before the driver row, between driver and vehicle, or before the vehicle row is killed every run. Every production route is proven through `app.NewMux`. Configured rest is proven at the loader, the rule and the route table. The driver and vehicle lock tests are deterministic and the lock order is fixed. Overlap and rest boundaries are tested in both directions, and the rest gap is computed from UTC across CBA/GYN. Replace, idempotence and rollback are covered. Cancel has the DB CHECK as a backstop. The 409, 422, 400 and 404 codes and bodies are exact.

**Issues found**: none in scope. Accepted residual: a shared lock taken after all three row locks (M15d, M15g) and the `cmd/api/main.go` pass-through (M12b) are not detectable by the black-box tests.

**Next steps**: none for this feature.
