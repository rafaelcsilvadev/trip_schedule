# API Design (shared by trip-sync, trip-allocation, daily-schedule, schedule-export)

**Specs**: `.specs/features/{trip-sync,trip-allocation,daily-schedule,schedule-export}/spec.md`
**Status**: Draft

One shared design because all four specs use the same schema, clock, error format and layers. Conforms to AD-001 to AD-004 in `.specs/STATE.md`.

---

## Architecture Overview

```mermaid
graph TD
    H[handler: HTTP, JSON, status codes] --> S[service: rules, transactions]
    S --> R[repository: pgx SQL, locks]
    S --> D[domain: pure rules, time, fixedwidth]
    R --> PG[(PostgreSQL 15)]
    H --> E[apierr: error to HTTP mapping]
```

- `domain` has no I/O: validation, conflict detection, local/UTC conversion, fixed-width formatting. Unit tests.
- `service` opens the transaction and orders the locks (AD-002).
- `repository` is the only code that runs SQL. Integration tests against real Postgres.
- `handler` decodes, calls a service, maps errors.

## Layout

```
cmd/api/main.go
internal/config/        env: DATABASE_URL, PORT, MIN_REST_HOURS
internal/domain/        trip.go, validate.go, conflict.go, tz.go, fixedwidth.go
internal/repository/    trips.go, refdata.go, tx.go
internal/service/       sync.go, allocate.go, cancel.go, schedule.go, export.go
internal/handler/       router.go, sync.go, allocate.go, schedule.go, export.go, errors.go
internal/apperr/        apperr.go (typed errors shared by service and handler)
migrations/             0001_schema.up.sql, 0002_seed.up.sql (+ .down.sql)
tests/                  integration and concurrency tests (package tests)
docker-compose.yml, Dockerfile, Makefile
```

Tests of pure `domain` code live in `internal/domain/*_test.go` (Go convention requires same package dir for unit tests); integration and HTTP tests live apart in `tests/`.

## Data Models

```sql
garages   (code text PK, name text)
terminals (code char(3) PK, city text, tz text)              -- IANA zone
drivers   (registration text PK CHECK (registration ~ '^[0-9]{1,8}$'), name text, garage_code FK)
vehicles  (prefix text PK CHECK (char_length(prefix) BETWEEN 1 AND 6), garage_code FK)
trips (
  id uuid PK DEFAULT gen_random_uuid(),
  external_id text UNIQUE NOT NULL,
  garage_code FK, line_code text, origin FK terminals, destination FK terminals,
  departure timestamptz, arrival timestamptz,
  status text CHECK (status IN ('scheduled','cancelled')),
  updated_at timestamptz,
  driver_registration FK NULL, vehicle_prefix FK NULL,
  CHECK ((driver_registration IS NULL) = (vehicle_prefix IS NULL)),
  CHECK (status <> 'cancelled' OR driver_registration IS NULL),
  CHECK (arrival > departure)
)
INDEX trips(driver_registration, departure) WHERE status='scheduled';
INDEX trips(vehicle_prefix, departure)     WHERE status='scheduled';
INDEX trips(garage_code, departure);
```

The CHECKs make "cancelled with allocation" and "driver without vehicle" impossible at the database level (CANCEL-06, ALLOC-01).

## Key Flows

**Sync (per item, own transaction).** Validate in `domain` (reference data loaded once per request into maps) → convert local to UTC → one statement:

```sql
INSERT INTO trips (...) VALUES (...)
ON CONFLICT (external_id) DO UPDATE SET ... , driver_registration = CASE WHEN EXCLUDED.status='cancelled' THEN NULL ELSE trips.driver_registration END,
                                       vehicle_prefix      = CASE WHEN EXCLUDED.status='cancelled' THEN NULL ELSE trips.vehicle_prefix END
WHERE trips.updated_at < EXCLUDED.updated_at
RETURNING (xmax = 0) AS inserted
```

No row returned means not newer: a follow-up `SELECT updated_at` decides `unchanged` (equal) or `stale` (older). `ON CONFLICT DO UPDATE` takes the row lock, so sync serializes with allocate on the trip row (CONC-06).

**Allocate (one transaction, AD-002).**
1. `SELECT ... FROM trips WHERE id=$1 FOR UPDATE` (404 if none; 409 if cancelled).
2. `SELECT ... FROM drivers WHERE registration=$2 FOR UPDATE`, then `vehicles ... FOR UPDATE` (422 if missing or garage mismatch).
3. Conflict queries against `scheduled` trips of the driver and of the vehicle, excluding this trip id (below).
4. Any conflict → rollback, 409 with the list. Else `UPDATE trips SET driver_registration, vehicle_prefix`.

Fixed order trip → driver → vehicle; one trip lock per transaction, so no lock cycle (CONC-05). Locking the driver and vehicle rows (not just the trips) is what serializes two different trips contending for the same driver (CONC-01 to 03).

**Conflict rules (`domain/conflict.go`, mirrored in SQL).**
- Vehicle: `other.departure < new.arrival AND new.departure < other.arrival`.
- Driver: conflict unless `new.departure - other.arrival >= rest` or `other.departure - new.arrival >= rest`. Reason `driver_overlap` when the intervals overlap, else `driver_rest`.
- SQL fetches only candidate rows (`other.arrival > new.departure - rest AND other.departure < new.arrival + rest`); the Go function classifies them, so the rule lives once in code and tests cover it directly.

**Cancel (one transaction).** `SELECT ... FOR UPDATE` the trip → `UPDATE status='cancelled', driver_registration=NULL, vehicle_prefix=NULL`. `updated_at` untouched (AD-004).

**Schedule and export.** One repository query returns the garage's trips joined with origin and destination terminals, driver and vehicle:

```sql
WHERE t.garage_code=$1
  AND t.departure >= $2 AND t.departure < $3  -- coarse UTC window: date ±1 day
```
then `domain` keeps rows whose `departure.In(originTZ)` date equals the requested date, sorts by `(departure, external_id)`. The window uses an indexed range, the zone filter is exact. The export formats the same slice with `fixedwidth`.

**Fixed width (`domain/fixedwidth.go`).** `num(v, w)` left-pads with zeros, `alpha(s, w)` right-pads with spaces. Each record builder asserts `len == 80`. The generated-at clock is passed in.

## Error Handling Strategy

| Scenario | Handling | Client sees |
| -------- | -------- | ----------- |
| Bad JSON, bad envelope, bad date, bad UUID | `ErrBadRequest` | 400 `{error:{code,message}}` |
| Unknown trip or garage | `ErrNotFound` | 404 |
| Unknown driver/vehicle, garage mismatch | `ErrUnprocessable` | 422 with code |
| Allocation conflict, cancelled trip | `ConflictError{Conflicts}` | 409 |
| Item invalid in sync | collected, not an HTTP error | 200, outcome `failed` |
| Database error | log with `slog`, hide detail | 500 `internal error`; in sync, item `failed` |

## Risks & Concerns

| Concern | Location | Impact | Mitigation |
| ------- | -------- | ------ | ---------- |
| Locks are app-level, a new code path could skip them | `service/allocate.go` | Silent double booking | Only `allocate` writes `driver_registration`; concurrency test (20 goroutines, `-count`) guards it |
| Sync applies time changes without re-checking allocation | `repository/trips.go` | Allocation may violate rules | Documented limitation (AD-004), listed in README |
| Day filter converts per row | schedule query | Slow on huge garages | Coarse indexed UTC window first, exact filter in Go |
| `docker compose` first start races Postgres | `docker-compose.yml` | API crashes on boot | `depends_on` with `condition: service_healthy`; migrate on start with retry |

## Tech Decisions

| Decision | Choice | Rationale |
| -------- | ------ | --------- |
| Public trip id | UUID, `gen_random_uuid()` (built into Postgres 13+) | No extension needed |
| Migrations | `golang-migrate` library run at API start, files embedded | One command (`docker compose up`) brings everything up |
| Test DB | Postgres from docker compose, `TEST_DATABASE_URL`, each test truncates trips | Real locks matter; no mocks for concurrency |
| Logging | `log/slog` JSON | Stdlib |
| Router | `http.ServeMux` patterns (`POST /trips/{id}/allocate`) | Go 1.22 stdlib |
