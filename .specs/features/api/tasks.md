# API Tasks

## Execution Protocol (MANDATORY -- do not skip)

Implement these tasks with the `tlc-spec-driven` skill: **activate it by name and follow its Execute flow and Critical Rules.** Do not search for skill files by filesystem path. The skill is the source of truth for the full flow (per-task cycle, sub-agent delegation, adequacy review, Verifier, discrimination sensor).

**If the skill cannot be activated, STOP and tell the user - do not proceed without it.**

---

**Design**: `.specs/features/api/design.md`
**Specs**: trip-sync, trip-allocation, daily-schedule, schedule-export
**Status**: Draft

---

## Test Coverage Matrix

> Generated from the spec and design. Guidelines found: none (no code yet) - strong defaults applied.

| Code Layer | Required Test Type | Coverage Expectation | Location Pattern | Run Command |
| ---------- | ------------------ | -------------------- | ---------------- | ----------- |
| domain (pure rules) | unit | All branches; 1:1 to spec ACs; every listed edge case | `internal/domain/*_test.go` | `go test ./internal/domain/...` |
| config, handler errors | unit | All branches | `internal/**/*_test.go` | `go test ./internal/config/... ./internal/handler/...` |
| service | unit | All branches with fake repository | `internal/service/*_test.go` | `go test ./internal/service/...` |
| repository | integration | Key query paths + error paths, real Postgres | `tests/repository_*_test.go` | `go test ./tests/... -run Repo` |
| handler / routes | integration | Every route: happy + every listed edge case + error paths | `tests/api_*_test.go` | `go test ./tests/...` |
| concurrency | integration | Race scenarios from CONC-01 to CONC-06 | `tests/concurrency_test.go` | `go test -race -count=10 ./tests/... -run Conc` |
| migrations, compose, Dockerfile, main, README | none | build gate only | - | build gate only |

## Gate Check Commands

> Integration tests need Postgres: `docker compose up -d db` and `TEST_DATABASE_URL`.

| Gate Level | When to Use | Command |
| ---------- | ----------- | ------- |
| Quick | Tasks with unit tests only | `go test ./internal/...` |
| Full | Tasks with integration tests | `go test -race ./...` |
| Build | Phase end, config-only tasks | `go build ./... && go vet ./... && go test -race ./...` |

---

## Execution Plan

Phases run in order; the first task of a phase starts after the previous phase's gate passes. Tasks within a phase run in order.

### Phase 1: Foundation

```
T1 → T2 → T3 → T4 → T5 → T6
```

### Phase 2: Domain rules (pure)

```
T7 → T8 → T9 → T10
```

### Phase 3: Sync

```
T11 → T12 → T13
```

### Phase 4: Allocation and cancel

```
T14 → T15 → T16 → T17 → T18
```

### Phase 5: Schedule and export

```
T19 → T20 → T21
```

### Phase 6: Delivery

```
T22 → T23
```

---

## Task Breakdown

### T1: Compose with Postgres 15 ✅

**What**: Compose with Postgres 15.
**Where**: `docker-compose.yml`
**Depends on**: None
**Requirement**: -

**Tools**:

- MCP: codegraph
- Skill: NONE

**Done when**:

- [x] `docker compose up -d db` reaches healthy
- [x] Exposes `DATABASE_URL` env for the api service
- [x] Gate passes

**Tests**: none
**Gate**: build

**Commit**: `chore(infra): add docker compose with postgres`

---

### T2: Schema migration ✅

**What**: Schema migration.
**Where**: `migrations/0001_schema.up.sql`
**Depends on**: T1
**Requirement**: SYNC-07

**Tools**:

- MCP: codegraph
- Skill: NONE

**Done when**:

- [x] Tables, CHECKs and partial indexes from design.md
- [x] `.down.sql` drops them
- [x] Gate passes

**Tests**: none
**Gate**: build

**Commit**: `feat(db): add schema migration`

---

### T3: Seed migration ✅

**What**: Seed migration.
**Where**: `migrations/0002_seed.up.sql`
**Depends on**: T2
**Requirement**: SYNC-15

**Tools**:

- MCP: codegraph
- Skill: NONE

**Done when**:

- [x] 2 garages (GAR01, GAR02), the 6 required terminals with zones, 4+ drivers and 4+ vehicles per garage
- [x] Gate passes

**Tests**: none
**Gate**: build

**Commit**: `feat(db): seed reference data`

---

### T4: Config loader ✅

**What**: Config loader.
**Where**: `internal/config/config.go`
**Depends on**: T3
**Requirement**: ALLOC-12

**Tools**:

- MCP: codegraph
- Skill: NONE

**Done when**:

- [x] `MIN_REST_HOURS` defaults to 8
- [x] invalid value fails startup
- [x] `DATABASE_URL` and `PORT` required or defaulted
- [x] Gate passes

**Tests**: unit
**Gate**: quick

**Commit**: `feat(config): load env config`

---

### T5: Error type and JSON error writer ✅

**What**: Error type and JSON error writer.
**Where**: `internal/handler/errors.go`
**Depends on**: T4
**Requirement**: SYNC-12

**Tools**:

- MCP: codegraph
- Skill: NONE

**Done when**:

- [x] Maps `ErrBadRequest`, `ErrNotFound`, `ErrUnprocessable`, `ConflictError` to 400, 404, 422, 409
- [x] Unknown error becomes 500 `internal error` without detail
- [x] Gate passes

**Tests**: unit
**Gate**: quick

**Commit**: `feat(api): add error mapping`

---

### T6: Server wiring with migrations ✅

**What**: Server wiring with migrations.
**Where**: `cmd/api/main.go`
**Depends on**: T5
**Requirement**: -

**Tools**:

- MCP: codegraph
- Skill: NONE

**Done when**:

- [x] Runs embedded migrations on start with retry
- [x] Serves the mux on `PORT`
- [x] `go build ./...` passes
- [x] Gate passes

**Tests**: none
**Gate**: build

**Commit**: `feat(api): wire server and migrations`

---

### T7: Time zone conversion ✅

**What**: Time zone conversion.
**Where**: `internal/domain/tz.go`
**Depends on**: None
**Requirement**: SYNC-07

**Tools**:

- MCP: codegraph
- Skill: NONE

**Done when**:

- [x] `ParseLocal(s, loc)` accepts only `YYYY-MM-DDTHH:MM:SS` and rejects `Z` or offsets
- [x] Local 20:00 CBA converts to 00:00 UTC next day
- [x] `LocalDate(instant, loc)` returns the origin-zone date
- [x] Gate passes

**Tests**: unit
**Gate**: quick

**Commit**: `feat(domain): add local time conversion`

---

### T8: Trip validation ✅

**What**: Trip validation.
**Where**: `internal/domain/validate.go`
**Depends on**: T7
**Requirement**: SYNC-13

**Tools**:

- MCP: codegraph
- Skill: NONE

**Done when**:

- [x] One table-driven case per rule SYNC-13 to SYNC-20
- [x] Returns every field error of an item, not only the first
- [x] Gate passes

**Tests**: unit
**Gate**: quick

**Commit**: `feat(domain): validate sync trips`

---

### T9: Conflict rules

**What**: Conflict rules.
**Where**: `internal/domain/conflict.go`
**Depends on**: T8
**Requirement**: ALLOC-02

**Tools**:

- MCP: codegraph
- Skill: NONE

**Done when**:

- [x] Driver overlap, driver rest and vehicle overlap classified
- [x] Gap of 8h00 allowed, 7h59 rejected
- [x] Vehicle touching at one instant allowed
- [x] Cancelled and self trips ignored
- [x] Gate passes

**Tests**: unit
**Gate**: quick

**Commit**: `feat(domain): add allocation conflict rules`

---

### T10: Fixed-width formatter ✅

**What**: Fixed-width formatter.
**Where**: `internal/domain/fixedwidth.go`
**Depends on**: T9
**Requirement**: EXPORT-02

**Tools**:

- MCP: codegraph
- Skill: NONE

**Done when**:

- [x] Header, detail and footer builders each return exactly 80 chars
- [x] Detail for the PDF sample equals the PDF example line
- [x] Padding rules numeric zeros left and alpha spaces right
- [x] Gate passes

**Tests**: unit
**Gate**: quick

**Commit**: `feat(domain): add fixed-width record builders`

---

### T11: Sync repository ✅

**What**: Sync repository.
**Where**: `internal/repository/trips.go`
**Depends on**: None
**Requirement**: SYNC-02

**Tools**:

- MCP: codegraph
- Skill: NONE

**Done when**:

- [x] Upsert with `WHERE trips.updated_at < EXCLUDED.updated_at`
- [x] Returns created, updated, unchanged or stale
- [x] Cancel via sync clears allocation
- [x] Concurrent upserts of one `external_id` leave one row
- [x] Gate passes

**Tests**: integration
**Gate**: full

**Commit**: `feat(repo): add trip upsert`

---

### T12: Sync service ✅

**What**: Sync service.
**Where**: `internal/service/sync.go`
**Depends on**: T11
**Requirement**: SYNC-09

**Tools**:

- MCP: codegraph
- Skill: NONE

**Done when**:

- [x] Processes each item in its own transaction
- [x] Builds summary whose counts add up to received
- [x] Database error on one item yields `failed` and continues
- [x] Gate passes

**Tests**: unit
**Gate**: quick

**Commit**: `feat(service): add trip sync service`

---

### T13: Sync handler ✅

**What**: Sync handler.
**Where**: `internal/handler/sync.go`
**Depends on**: T12
**Requirement**: SYNC-12

**Tools**:

- MCP: codegraph
- Skill: NONE

**Done when**:

- [x] `POST /sync/trips` returns 200 with summary and per-item results
- [x] 400 for bad JSON, missing, empty or over 1000 trips
- [x] Resending the PDF payload twice gives `created` then `unchanged`
- [x] Gate passes

**Tests**: integration
**Gate**: full

**Commit**: `feat(api): add POST /sync/trips`

---

### T14: Allocation repository with locks ✅

**What**: Allocation repository with locks.
**Where**: `internal/repository/allocate.go`
**Depends on**: None
**Requirement**: CONC-01

**Tools**:

- MCP: codegraph
- Skill: NONE

**Done when**:

- [x] Locks trip, driver, vehicle in that order inside one transaction
- [x] Candidate-conflict queries only on scheduled trips excluding the trip itself
- [x] Rollback leaves previous allocation intact
- [x] Gate passes

**Tests**: integration
**Gate**: full

**Commit**: `feat(repo): add locked allocation`

---

### T15: Allocate service ✅

**What**: Allocate service.
**Where**: `internal/service/allocate.go`
**Depends on**: T14
**Requirement**: ALLOC-01

**Tools**:

- MCP: codegraph
- Skill: NONE

**Done when**:

- [x] Maps garage mismatch, unknown driver or vehicle, cancelled trip to typed errors
- [x] Replace and same-pair idempotence
- [x] Uses `domain.Conflicts` with configured rest
- [x] Gate passes

**Tests**: unit
**Gate**: quick

**Commit**: `feat(service): add allocate service`

---

### T16: Allocate handler ✅

**What**: Allocate handler.
**Where**: `internal/handler/allocate.go`
**Depends on**: T15
**Requirement**: ALLOCV-01

**Tools**:

- MCP: codegraph
- Skill: NONE

**Done when**:

- [x] `POST /trips/{id}/allocate` returns 200, 400, 404, 409 with conflict list, 422
- [x] Covers ALLOC-01 to ALLOC-10 and ALLOCV-01 to ALLOCV-04
- [x] Gate passes

**Tests**: integration
**Gate**: full

**Commit**: `feat(api): add POST /trips/{id}/allocate`

---

### T17: Cancel service and handler

**What**: Cancel service and handler.
**Where**: `internal/service/cancel.go`
**Depends on**: T16
**Requirement**: CANCEL-01

**Tools**:

- MCP: codegraph
- Skill: NONE

**Done when**:

- [x] `POST /trips/{id}/cancel` clears allocation and keeps the trip
- [x] Second cancel returns 200 unchanged
- [x] Freed driver can be allocated to a previously conflicting trip
- [x] Gate passes

**Tests**: integration
**Gate**: full

**Commit**: `feat(api): add POST /trips/{id}/cancel`

---

### T18: Concurrency tests

**What**: Concurrency tests.
**Where**: `tests/concurrency_test.go`
**Depends on**: T17
**Requirement**: CONC-03

**Tools**:

- MCP: codegraph
- Skill: NONE

**Done when**:

- [x] 20 goroutines on one driver and overlapping trips give exactly one 200
- [x] Opposite lock order test finishes without deadlock
- [x] Sync vs allocate vs cancel leaves no cancelled trip with allocation
- [x] Passes with `-race -count=10`
- [x] Gate passes

**Tests**: integration
**Gate**: full

**Commit**: `test(alloc): add concurrency tests`

---

### T19: Schedule repository

**What**: Schedule repository.
**Where**: `internal/repository/schedule.go`
**Depends on**: None
**Requirement**: SCHED-01

**Tools**:

- MCP: codegraph
- Skill: NONE

**Done when**:

- [x] Returns trips of the garage in a UTC window joined with terminals, driver, vehicle
- [x] Garage lookup for 404
- [x] Gate passes

**Tests**: integration
**Gate**: full

**Commit**: `feat(repo): add schedule query`

---

### T20: Schedule service and handler ✅

**What**: Schedule service and handler.
**Where**: `internal/service/schedule.go`
**Depends on**: T19
**Requirement**: SCHED-04

**Tools**:

- MCP: codegraph
- Skill: NONE

**Done when**:

- [x] Filters by origin-local date, sorts by departure then external_id
- [x] `GET /garages/{code}/daily-schedule` covers SCHED-01 to SCHED-09 and SCHEDV-01 to SCHEDV-02
- [x] 23:30 CBA trip lands on its local date
- [x] Gate passes

**Tests**: integration
**Gate**: full

**Commit**: `feat(api): add daily schedule endpoint`

---

### T21: Export service and handler ✅

**What**: Export service and handler.
**Where**: `internal/service/export.go`
**Depends on**: T20
**Requirement**: EXPORT-01

**Tools**:

- MCP: codegraph
- Skill: NONE

**Done when**:

- [x] `GET /garages/{code}/export` returns text/plain with header, details, footer
- [x] Every line is 80 chars and ends with `\n`
- [x] Same trips and order as the schedule
- [x] Empty day gives header and footer with zero counts
- [x] Gate passes

**Tests**: integration
**Gate**: full

**Commit**: `feat(api): add fixed-width export endpoint`

---

### T22: Dockerfile ✅

**What**: Dockerfile.
**Where**: `Dockerfile`
**Depends on**: None
**Requirement**: -

**Tools**:

- MCP: codegraph
- Skill: NONE

**Done when**:

- [x] `docker compose up` starts db and api, api answers a sync request
- [x] Gate passes

**Tests**: none
**Gate**: build

**Commit**: `chore(infra): add api dockerfile`

---

### T23: README run, tests and wrap-up ✅

**What**: README run, tests and wrap-up.
**Where**: `README.md`
**Depends on**: T22
**Requirement**: -

**Tools**:

- MCP: codegraph
- Skill: NONE

**Done when**:

- [x] Fills how to run, how to test, what was left out and time spent
- [x] Records any decision changed during implementation
- [x] Gate passes

**Tests**: none
**Gate**: build

**Commit**: `docs: complete README`

---

## Phase Execution Map

```
Phase 1 → Phase 2 → Phase 3 → Phase 4 → Phase 5 → Phase 6
```
