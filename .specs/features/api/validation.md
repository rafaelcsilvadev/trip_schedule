# API (cross-cutting) Validation

## Validation: api (cross-cutting) - PASS

**Date**: 2026-12-03
**Design / Tasks**: `.specs/features/api/design.md`, `.specs/features/api/tasks.md`
**Diff range**: `925a79e..2171d95` (main, T1 to T23)
**Verifier**: independent sub-agent (author ≠ verifier)

This verdict covers only the cross-cutting checks: tasks, build gate, wiring, isolation and code quality. Each feature has its own verdict:

| Feature | Verdict | Report |
| ------- | ------- | ------ |
| trip-sync | PASS | `.specs/features/trip-sync/validation.md` |
| daily-schedule | PASS | `.specs/features/daily-schedule/validation.md` |
| trip-allocation | FAIL (CONC-02 untested; weak driver-lock race test) | `.specs/features/trip-allocation/validation.md` |
| schedule-export | FAIL (surviving mutant E2; EXPORTV body) | `.specs/features/schedule-export/validation.md` |

---

## Task Completion

| Task | Status | Notes |
| ---- | ------ | ----- |
| T1 to T8, T10 to T16, T20 to T23 | ✅ Done | One commit each, in plan order |
| T9, T17, T18, T19 | ✅ Done | All boxes checked, but the heading lacks ✅ (bookkeeping) |
| T14 | ✅ Done | Commit subject `feat(repo): add allocation repository with locks` differs from the planned `feat(repo): add locked allocation` |
| Extra | - | `6fedf94 refactor(api): move typed errors to apperr package`, a separate refactor commit as CLAUDE.md requires |

tasks.md header still says `Status: Draft`. STATE.md Handoff is stale ("Next: approve tasks, execute T1"). trip-sync traceability is all `Pending`.

---

## Cross-Cutting Evidence

| Check | Evidence | Result |
| ----- | -------- | ------ |
| Error mapping 400/404/422/409/500 | `internal/handler/errors_test.go:35` (kinds), `:69` (conflict list), `:81` (500 without detail) | ✅ |
| `MIN_REST_HOURS` wiring | `cmd/api/main.go:61` → `cmd/api/main.go:92` passes `cfg.MinRest` to `service.NewAllocate` | ✅ |
| Config defaults and failures | `internal/config/config_test.go:24-29` | ✅ |
| DB invariants backstop the rules | `migrations/0001_schema.up.sql:36-38` (pair both-or-none, cancelled has no driver, arrival > departure) | ✅ |
| Lock order trip → driver → vehicle (AD-002) | `internal/repository/allocate.go:52-80`; proven by NOWAIT probes `tests/repository_allocate_test.go:84-95` | ✅ |

---

## Discrimination Sensor (all features)

One temporary `git worktree` (detached HEAD) under the session scratchpad. 21 scripted mutations plus 2 targeted reruns. Baseline `git status --porcelain` was empty before and after cleanup (match). `git worktree list` shows only main. `git stash` was never used.

| Area | Mutations | Killed | Survived | Equivalent |
| ---- | --------- | ------ | -------- | ---------- |
| Sync / `updated_at` (P0) | 7 | 7 | 0 | 0 |
| Allocation locks / overlap / rest / cancel (P0) | 10 | 9 | 0 | 1 (A9) |
| Schedule | 1 | 1 | 0 | 0 |
| Export | 3 | 1 | 1 (E2) | 1 (E4) |

**Sensor result**: 18/19 non-equivalent killed. Per-mutation detail is in each feature's report.

---

## Code Quality

| Principle | Status |
| --------- | ------ |
| Minimum code | ✅ thin `net/http` + `pgx` layers, no framework |
| Surgical changes | ✅ |
| No scope creep | ✅ (no CRUD, auth or extra endpoints) |
| Matches patterns | ✅ handler → service → repository/domain as designed |
| Spec-anchored outcome check | see feature reports |
| Per-layer Coverage Expectation | see feature reports (concurrency matrix incomplete: CONC-02) |
| Every test maps to a spec requirement | ✅ tests carry AC ids in comments |
| Documented guidelines followed: `CLAUDE.md` (tests apart in `tests/`, Conventional Commits, small commits) | ✅ |

Design drift (not defects): design lists a `Makefile` and `internal/handler/router.go`, and neither exists (routes register in `cmd/api/main.go`). Schedule sorting happens in SQL, not in `domain`.

---

## Gate Check

- **Gate command**: `go build ./... && go vet ./... && go test -race ./...`
- **Environment**: `TEST_DATABASE_URL=postgres://trip:trip@localhost:5432/trip_schedule?sslmode=disable`. Container `trip_schedule-db-1` (`postgres:15-alpine`) was healthy.
- **Result**: exit 0. 190 passed, 0 failed, 0 skipped (includes subtests).
- **Concurrency matrix**: `go test -race -count=10 ./tests/... -run Conc` gave 40 passed, 0 failed.
- **Test count before**: 0 (greenfield). **After**: 190.
- **Risk**: without `TEST_DATABASE_URL`, every integration test calls `t.Skip` (`tests/helpers_test.go:21-23`), so the gate as written in tasks.md goes green with no DB coverage. Recommendation: fail instead of skip when `CI` is set, or add the env var to the gate command.

---

## Summary

**Overall**: ✅ cross-cutting ready. ❌ 2 of 4 features need test fixes before the whole delivery is done.

**Gate**: 190 passed.
**Sensor**: 18/19 non-equivalent killed.

**Next steps**: fix tasks in trip-allocation (Fix 1, Fix 2) and schedule-export (Fix 1, Fix 2), then re-verify those two features. Mark T9/T17/T18/T19 headings ✅, set tasks.md Status, refresh STATE.md Handoff and the spec traceability tables.
