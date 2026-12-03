# Trip Allocation and Cancellation Validation

## Validation: trip-allocation - FAIL

**Date**: 2026-12-03
**Spec**: `.specs/features/trip-allocation/spec.md` (as of `0e7448d`, unchanged at HEAD)
**Diff range**: `925a79e..2409ba8` (main; allocation surface: T4, T9, T14, T15, T16, T17, T18, fix commits `46f5a96`, `bf8bd48`, `0e7448d`, and round-2 fix commits `37b665b`, `c8af7fd`, `d85cfb3`; `2409ba8` is docs for other features)
**Verifier**: independent sub-agent (author ≠ verifier), re-verification round 3 of 3

The round-2 fixes work. M11, M12 and M15 are now killed: M11 by `TestAllocateAppliesConfiguredRestToConflicts` and the app test, M12 by `TestAppMuxAppliesConfiguredMinRest`, and M15 5/5 by `TestConcHeldLockDoesNotBlockUnrelatedRows`. All 28 ACs now have evidence that matches the spec outcome. The verdict is still FAIL, on one new Minor gap. `d85cfb3` moved the production route table into `internal/app.NewMux`, but only the allocate route and `/healthz` are tested through it. Removing the cancel route from `NewMux` (M17) survives 3/3, so nothing proves that `POST /trips/{id}/cancel` is served in production. The sync, schedule and export routes have the same blind spot (M20-M22), but they belong to other features. No behavior defect was found in the current code. This is the last fix→re-verify round, so the gap goes to the user.

---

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
| Round-2 Fix 1 (ALLOC-12 rule) | ✅ Done | `37b665b`: service built with 12h, slot 10h before departure → one `driver_rest`, no write |
| Round-2 Fix 3 (CONC-04 blocking) | ✅ Done | `c8af7fd`: driver row held in a side tx; the 3 unrelated triples must return 200 within 5s, the held request must still wait, then succeed |
| Round-2 Fix 2 (wiring, option A) | ⚠️ Partial | `d85cfb3`: route table moved to `internal/app/app.go:16`; tests cover the allocate route with 12h and `/healthz`, not the cancel route |

---

## Spec-Anchored Acceptance Criteria

| Criterion | Spec-defined outcome | `file:line` + assertion | Result |
| --------- | -------------------- | ----------------------- | ------ |
| ALLOC-01 valid pair stored | 200 with `{id, driver_registration, vehicle_prefix}`, pair stored | `tests/api_allocate_test.go:117` - `got != (allocResponse{ID: id, DriverRegistration: "12345", VehiclePrefix: "40512"})`; `:120` - `wantAllocation(t, pool, id, "12345", "40512")` | ✅ PASS |
| ALLOC-02 driver overlap | 409, reason `driver_overlap`, nothing stored | `tests/api_allocate_test.go:138` - `c.Reason != "driver_overlap" \|\| c.ID != other \|\| c.ExternalID != "T-OTHER"`; `:142` - `wantAllocation(t, pool, id, "", "")` | ✅ PASS |
| ALLOC-03 rest under minimum, either order | 409 `driver_rest`, nothing stored | `tests/api_allocate_test.go:157` - `Conflicts[0].Reason != "driver_rest"`; `:160` nothing stored; other order `internal/domain/conflict_test.go:43`, assert `:57` - `got[0].Reason != tc.reason` | ✅ PASS |
| ALLOC-04 vehicle overlap | 409 `vehicle_overlap`, nothing stored | `tests/api_allocate_test.go:182` - `Conflicts[0].Reason != "vehicle_overlap"`; `:185` nothing stored | ✅ PASS |
| ALLOC-05 gap exactly 8h allowed | 200 | `tests/api_allocate_test.go:164` - `status != http.StatusOK`; `:167` stored; `internal/domain/conflict_test.go:42,44` both directions | ✅ PASS |
| ALLOC-06 vehicle touching allowed | 200 | `tests/api_allocate_test.go:189` - `status != http.StatusOK`; `internal/domain/conflict_test.go:79-80` | ✅ PASS |
| ALLOC-07 cancelled trip | 409 `trip_cancelled`, nothing stored | `tests/api_allocate_test.go:204` - `code != "trip_cancelled"`; `:207` | ✅ PASS |
| ALLOC-08 replace atomically | new pair stored | `tests/api_allocate_test.go:219` - `wantAllocation(t, pool, id, "12346", "40513")` | ✅ PASS |
| ALLOC-09 conflicting replacement keeps old | 409, old pair kept | `tests/api_allocate_test.go:229` - `status != http.StatusConflict`; `:232` - `wantAllocation(t, pool, id, "12345", "40512")`; `tests/repository_allocate_test.go:224` rollback | ✅ PASS |
| ALLOC-10 same pair idempotent | 200, no write | `tests/api_allocate_test.go:241`; `internal/service/allocate_test.go:182` - `if f.assigned` | ✅ PASS |
| ALLOC-11 compare UTC instants | UTC, never wall-clock | `tests/api_allocate_test.go:350-354` (CBA UTC-4 / GYN UTC-3, 7h59 → 409, 8h00 → 200), assert `:366` - `status != c.wantStatus`; `:370` - `got[0].Reason != "driver_rest"` | ✅ PASS |
| ALLOC-12 `MIN_REST_HOURS`, default 8 | env value is the rest the rule enforces | loader `internal/config/config_test.go:24-25` - `cfg.MinRest != tc.wantRest` (default 8h, `"12"` → 12h); rule `internal/service/allocate_test.go:209` - `ce.Code != "allocation_conflict"`, `:213` - `list[0].Reason != domain.ReasonDriverRest` (12h rest, 10h gap), `:216` - `f.assigned`; query `:196` - `f.gotMinRest != 5*time.Hour`; wiring `tests/app_test.go:23` - `status != http.StatusConflict`, `:26` - `got[0].Reason != "driver_rest"`, `:29` nothing stored (12h through `app.NewMux`) | ✅ PASS (M10, M11, M12 killed; `cmd/api/main.go:59` pass-through is build-gate only, see M12b) |
| CONC-01 same driver, two requests | one 200, one 409 | `tests/concurrency_test.go:114` (driver row held), `:129` - `wins != 1 \|\| conflicts != n-1`; `:138` - `stored != 1` | ✅ PASS (M4 5/5) |
| CONC-02 same vehicle, two requests | one 200, others 409 | `tests/concurrency_test.go:155` (vehicle row held), `:171` - `wins != 1 \|\| conflicts != len(drivers)-1`; `:180` - `stored != 1` | ✅ PASS (M5 5/5) |
| CONC-03 N-way same driver | exactly one 200 | `tests/concurrency_test.go:129`, `:138` | ✅ PASS |
| CONC-04 unrelated rows accepted, not blocked | all 200, no blocking on unrelated rows | `tests/concurrency_test.go:277` - all 200; `:316` - `o.status != http.StatusOK` while driver `12345` is held, `:320-321` - 5s deadline `"unrelated allocations blocked"`; `:325-326` held request must still wait; `:332` - held request 200 after release | ✅ PASS (M15 killed 5/5) |
| CONC-05 opposite order, no deadlock | completes | `tests/concurrency_test.go:219` - all 200; `:223` 60s deadlock guard | ✅ PASS |
| CONC-06 sync vs allocate serialized | consistent final state | `tests/concurrency_test.go:252` no 5xx; `:257` - `st != "cancelled"`; `:260` - `wantAllocation(t, pool, id, "", "")` | ✅ PASS |
| CANCEL-01 cancel releases pair | 200 `{id, status}`, `cancelled`, pair cleared | `tests/api_cancel_test.go:74` - `got != (cancelResponse{ID: id, Status: "cancelled"})`; `:78`; `:81` | ✅ PASS (handler level; production route not proven, M17) |
| CANCEL-02 kept in schedule and export | queryable | `tests/api_cancel_test.go:78` row kept; `tests/api_schedule_test.go:225` - `cancelled.Status != "cancelled" \|\| cancelled.Allocation != nil`; `tests/api_export_test.go:91` `C` record | ✅ PASS |
| CANCEL-03 freed resources reusable | 200 on previously conflicting trip | `tests/api_cancel_test.go:121` 409 before; `:127` - `status != http.StatusOK`; `:130` | ✅ PASS |
| CANCEL-04 cancel twice | 200, no change | `tests/api_cancel_test.go:90`; `:95` - `st != "cancelled" \|\| !updated.Equal(allocBase)` | ✅ PASS |
| CANCEL-05 unknown id | 404 | `tests/api_cancel_test.go:106` - `status != http.StatusNotFound` | ✅ PASS |
| CANCEL-06 cancel vs allocate | never cancelled with allocation | `tests/concurrency_test.go:257-260`; DB CHECK `migrations/0001_schema.up.sql:37` | ✅ PASS |
| ALLOCV-01 bad body | 400 + error body | `tests/api_allocate_test.go:263` - `status != http.StatusBadRequest`; `:267` code and message | ✅ PASS |
| ALLOCV-02 unknown driver or vehicle | 422 `driver_not_found` / `vehicle_not_found` | `tests/api_allocate_test.go:281-282`, assert `:289`, `:292` - `code != tc.code`; `:295` nothing stored | ✅ PASS |
| ALLOCV-03 garage mismatch | 422 `garage_mismatch` | `tests/api_allocate_test.go:283-284`, assert `:292` | ✅ PASS |
| ALLOCV-04 trip id | 400 malformed, 404 unknown | `tests/api_allocate_test.go:305`, `:313` | ✅ PASS |

**Status**: ✅ 28/28 ACs have evidence matching the spec outcome. No spec-precision gaps. The open gap is in route wiring, not in an AC assertion: every CANCEL test builds its own mux (`tests/api_cancel_test.go:27`), so the production table is not exercised for cancel.

---

## Discrimination Sensor

Isolated scratch: `git worktree add --detach <scratchpad>/wt HEAD` (`2409ba8`). Each mutant was applied by an exact single-match text replacement, the scratch was built, the tests ran with `go test -race -count=1 -timeout 240s -json ./...` serially against the compose Postgres, and `git checkout -- .` restored the scratch. The worktree was then removed with `git worktree remove --force` and pruned. `git status --porcelain` of the real tree matched the baseline before and after (only the expected untracked `.specs/LESSONS.md`, `.specs/lessons.json` and this file). `git stash` was never used (stash list empty).

| Mutation | File:line | Description | Runs | Killed? |
| -------- | --------- | ----------- | ---- | ------- |
| M1 | `internal/domain/conflict.go:41` | overlap made inclusive (touching = overlap) | 1 | ✅ Killed (`TestVehicleConflicts`, `TestDriverConflicts`, `TestAllocateVehicleTouchingAllowed`) |
| M2 | `internal/domain/conflict.go:56` | rest `<` → `<=` (exactly 8h rejected) | 1 | ✅ Killed (`TestDriverConflicts`, `TestAllocateExactRestAllowed`) |
| M3 | `internal/domain/conflict.go:56` | rest checked only after the target | 1 | ✅ Killed (`TestAPIAllocateRestBoundary`, `TestAPIAllocateRestUsesUTCAcrossZones`, `TestAppMuxAppliesConfiguredMinRest`, domain and service tests) |
| M4 | `internal/repository/allocate.go:64` | driver row `FOR UPDATE` removed | 5 | ✅ Killed 5/5 (`TestConcSameDriverOverlappingTripsOneWinner`, `TestRepoAllocLockOrder...`) |
| M5 | `internal/repository/allocate.go:73` | vehicle row `FOR UPDATE` removed | 5 | ✅ Killed 5/5 (`TestConcSameVehicleOverlappingTripsOneWinner`, `TestRepoAllocLockOrder...`) |
| M6 | `internal/repository/allocate.go:64-80` | lock order changed to trip → vehicle → driver | 5 | ✅ Killed 5/5 (`TestRepoAllocLockOrder...`, `TestRepoAllocLockReportsMissingRowsAndState`) |
| M7 | `internal/service/allocate_pg.go:25` | rollback on failure removed (locks leak) | 1 | ✅ Killed (suite times out at 240s on leaked row locks) |
| M8 | `internal/service/allocate.go:65` | cancelled-trip check removed | 1 | ✅ Killed (`TestAPIAllocateCancelledTrip`, `TestAllocateCancelledTrip`, `TestConcSync...`) |
| M9 | `internal/service/allocate.go:72` | same-pair no-write branch removed | 1 | ✅ Killed (`TestAllocateSamePairIsIdempotent`) |
| M10 | `internal/config/config.go:47` | `MIN_REST_HOURS` ignored by the loader | 1 | ✅ Killed (`TestLoad`) |
| M11 | `internal/service/allocate.go:85` | rule uses hardcoded `8*time.Hour` instead of `s.minRest` | 1 | ✅ Killed (`TestAllocateAppliesConfiguredRestToConflicts`, `TestAppMuxAppliesConfiguredMinRest`) - was ❌ in round 2 |
| M12 | `internal/app/app.go:22` | allocate service wired with `8*time.Hour`, not `minRest` | 1 | ✅ Killed (`TestAppMuxAppliesConfiguredMinRest`) - was ❌ in round 2 |
| M12b | `cmd/api/main.go:59` | `app.NewMux(pool, 8*time.Hour)` instead of `cfg.MinRest` | 1 | ⚪ Survived - accepted: `main` is "build gate only" in the Test Coverage Matrix (`.specs/features/api/tasks.md:28`), and round-2 Fix 2 option A defined `NewMux` as the tested seam |
| M13 | `internal/repository/cancel.go:25` | cancel keeps the pair | 1 | ✅ Killed (CHECK violation; `TestAPICancel*`, `TestConcSync...`) |
| M14 | `internal/repository/allocate.go:91` | driver candidate window drops the rest before departure | 1 | ✅ Killed (`TestAPIAllocateRestBoundary`, `TestAPIAllocateRestUsesUTCAcrossZones`, `TestAppMuxAppliesConfiguredMinRest`) |
| M15 | `internal/repository/allocate.go:51` | global `pg_advisory_xact_lock(42)` at the start of `Lock` | 5 | ✅ Killed 5/5 (`TestConcHeldLockDoesNotBlockUnrelatedRows`) - was ❌ 0/5 in round 2 |
| M16 | `internal/service/allocate.go:86` | vehicle conflicts dropped (`vehicleSlots[:0]`) | 1 | ✅ Killed (`TestAPIAllocateVehicleOverlapAndBoundary`, `TestConcSameVehicle...`, service tests) |
| M17 | `internal/app/app.go:23` | cancel route not registered in `NewMux` | 3 | ❌ Survived 0/3 |
| M18 | `internal/app/app.go:22` | allocate route not registered in `NewMux` | 1 | ✅ Killed (`TestAppMuxAppliesConfiguredMinRest`) |
| M19 | `internal/app/app.go:19` | `/healthz` returns 503 | 1 | ✅ Killed (`TestAppMuxServesHealthz`) |
| M20 | `internal/app/app.go:21` | sync route not registered (trip-sync feature) | 1 | ⚪ Survived - out of this feature's ACs; same fix as M17 |
| M21 | `internal/app/app.go:24` | schedule route not registered (daily-schedule feature) | 1 | ⚪ Survived - out of this feature's ACs; same fix as M17 |
| M22 | `internal/app/app.go:25` | export route not registered (schedule-export feature) | 1 | ⚪ Survived - out of this feature's ACs; same fix as M17 |

**Sensor depth**: P0 (data integrity and concurrency): 23 manual mutations, lock mutants run 5 times each.
**Result**: 18/19 in-scope mutants killed (M12b accepted by the coverage matrix; M20-M22 belong to other features). 1 in-scope survivor: M17 - ❌ FAIL.

Why M17 matters: the cancel handler is correct and well tested, but every cancel test registers it on a mux built inside the test. `NewMux` is the production route table and `d85cfb3` made it testable, yet only its allocate route and `/healthz` are exercised. A dropped or mistyped cancel registration ships as a 404 on `POST /trips/{id}/cancel` with a green suite.

---

## Code Quality

| Principle | Status |
| --------- | ------ |
| Minimum code | ✅ |
| Surgical changes | ✅ `37b665b` and `c8af7fd` touch tests only; `d85cfb3` moves the route table unchanged (diff verified) |
| No scope creep | ✅ |
| Matches patterns | ✅ New tests reuse `newAlloc`, `race`, `allocCall`, `insertTrip`, `postAllocate`, `wantAllocation` |
| Spec-anchored outcome check | ✅ All asserted values match spec outcomes |
| Per-layer Coverage Expectation | ⚠️ Routes are covered per handler, but the production route table covers only allocate and healthz (M17) |
| Every test maps to a spec requirement | ✅ `TestAppMuxServesHealthz` maps to the api feature's health route |
| Documented guidelines followed: `CLAUDE.md`, `.specs/features/api/tasks.md` | ✅ |

---

## Edge Cases

- [x] Trip being allocated is ignored: `internal/domain/conflict_test.go:100-113`; `tests/repository_allocate_test.go:183-191`.
- [x] Cancelled other trip not counted: `internal/domain/conflict_test.go:107-111`; `tests/repository_allocate_test.go:162`.
- [x] New trip between two neighbors checks both: `internal/domain/conflict_test.go:115-127`.
- [x] Trip crossing midnight and two zones: `tests/api_allocate_test.go:350-354`; gap computed from UTC instants.
- [x] Failed transaction rolls back and releases locks: `tests/repository_allocate_test.go:216-226`; `tests/api_allocate_test.go:232`; M7 shows a leak hangs the suite.

---

## Gate Check

- **Gate command**: `go build ./... && go vet ./... && go test -race -count=1 ./...` with `TEST_DATABASE_URL=postgres://trip:trip@localhost:5432/trip_schedule?sslmode=disable`.
- **Result**: exit 0. 201 passed (106 top-level tests + subtests), 0 failed, 0 skipped. Packages `internal/config`, `internal/domain`, `internal/handler`, `internal/service`, `tests` pass; `cmd/api` and `internal/app` have no test files.
- **Concurrency repeat**: `go test -race -count=5 -run 'Conc|AppMux' ./tests/` gave 45 passed, 0 failed (7 Conc + 2 AppMux tests × 5).
- **Test count before round-2 fixes**: 197. **After**: 201. **Delta**: +4 (`TestAllocateAppliesConfiguredRestToConflicts`, `TestConcHeldLockDoesNotBlockUnrelatedRows`, `TestAppMuxAppliesConfiguredMinRest`, `TestAppMuxServesHealthz`). No test removed or weakened.
- **Skipped tests**: none.

---

## Fix Plans

### Fix 1: production route table does not prove the cancel route (Minor)

- **Root cause**: `tests/app_test.go` drives `app.NewMux` only through allocate and `/healthz`; cancel tests build their own mux (`tests/api_cancel_test.go:27`).
- **Options**: (A, recommended) add one test in `tests/app_test.go` that cancels a scheduled trip through `app.NewMux` and asserts 200 with `{id, status: "cancelled"}`. Cheap, and it closes M17. Optionally make it table-driven over every route in `NewMux` (sync, schedule, export too), asserting each is not 404/405, which also closes M20-M22. (B) Accept the gap as composition-root wiring, same as M12b. Cheaper, but `internal/app` is now testable code and the precedent from M12 was to test it.
- **Done when**: removing `internal/app/app.go:23` fails a test.

---

## Requirement Traceability Update

| Requirement | Previous Status | New Status |
| ----------- | --------------- | ---------- |
| ALLOC-01 to ALLOC-11 | ✅ Verified | ✅ Verified |
| ALLOC-12 | ❌ Needs Fix | ✅ Verified |
| CONC-01 to CONC-03, CONC-05, CONC-06 | ✅ Verified | ✅ Verified |
| CONC-04 | ⚠️ Partial | ✅ Verified |
| CANCEL-01 | ✅ Verified | ⚠️ Verified at handler level; production route unproven (Fix 1) |
| CANCEL-02 to CANCEL-06 | ✅ Verified | ✅ Verified |
| ALLOCV-01 to ALLOCV-04 | ✅ Verified | ✅ Verified |

---

## Summary

**Overall**: ❌ Not Ready (one Minor wiring-discrimination gap; no behavior defect found)

**Spec-anchored check**: 28/28 ACs matched the spec outcome. 0 spec-precision gaps.
**Sensor**: 18/19 in-scope mutants killed. Survivor: M17 (cancel route unregistered in `app.NewMux`). M11, M12, M15 from round 2 are killed.
**Gate**: 201 passed, 0 failed.

**What works**: configured rest proven at loader, rule and route table; non-blocking on unrelated rows measured with a held lock; deterministic driver and vehicle lock tests; fixed lock order; overlap and rest boundaries in both directions; UTC rest across CBA/GYN; replace, idempotence and rollback; cancel with the DB CHECK backstop; exact 409/422/400/404 codes and bodies.

**Issues found**: the production route table does not prove the cancel route (M17).

**Next steps**: this was fix→re-verify round 3 of 3, so escalate to the user: either apply Fix 1 option A (one test in `tests/app_test.go`) or accept the gap explicitly.
