# Trip Allocation and Cancellation Specification

## Problem Statement

Dispatchers assign a driver and a vehicle to each trip, and cancel trips. Assignments must never double-book a driver or a vehicle, and drivers must get a minimum rest between trips, even when two dispatchers act at the same moment.

## Goals

- [ ] No two scheduled trips ever share a driver with overlapping time, or with less than the minimum rest between them.
- [ ] No two scheduled trips ever share a vehicle with overlapping time.
- [ ] Under concurrent allocation of conflicting trips, exactly one succeeds.
- [ ] Cancelling a trip frees its driver and vehicle and keeps the trip in history.

## Out of Scope

| Feature | Reason |
| ------- | ------ |
| Un-allocate endpoint | Not requested; replace or cancel covers the need |
| Reactivating a cancelled trip by API | Only the legacy sync can change status back (AD-004) |
| Re-checking conflicts when sync moves an allocated trip | Known limitation (AD-004), listed in README |
| Vehicle rest or maintenance windows | Challenge only defines driver rest |
| Driver working-hours limits per day or week | Not requested |

---

## Assumptions & Open Questions

| Assumption / decision | Chosen default | Rationale | Confirmed? |
| --------------------- | -------------- | --------- | ---------- |
| Concurrency control | Row locks on trip, then driver, then vehicle, in one transaction (AD-002) | Serializes dispatchers on the same driver or vehicle | y |
| Time basis | UTC instants of `departure` and `arrival` (AD-003) | Zones differ between origin and destination | y |
| Vehicle overlap | Trips A and B overlap when `A.departure < B.arrival` and `B.departure < A.arrival`. A vehicle may depart at the exact instant another arrives | Half-open intervals are the usual reading of "overlapping" | n |
| Driver rest | Gap between the arrival of one trip and the departure of the next must be at least `MIN_REST_HOURS` (default 8). A gap of exactly 8h is allowed. The rule also forbids overlap, and applies in both directions around the new trip | "Mínimo de 8 horas" reads as greater than or equal | n |
| Rest config | Environment variable `MIN_REST_HOURS`, integer hours, default 8 | Challenge: value comes from configuration | y |
| Trips counted for conflicts | Only `scheduled` trips of the same driver or vehicle, excluding the trip being allocated | Cancelled trips hold no allocation; excluding self makes replacement and same-pair re-allocation work | y |
| Driver and vehicle garage | Both must belong to the trip's garage, else 422 | Model ties each to a garage; mixing garages is an operational error | n |
| Driver or vehicle not found | 422 with code `driver_not_found` / `vehicle_not_found` | The path is valid, the body references a missing resource | n |
| Trip not found or malformed id | 404 for unknown id; 400 for an id that is not a UUID | Standard | y |
| Conflict response | 409 with the list of conflicting trips (`id`, `external_id`, `departure`, `arrival`, reason `driver_overlap`, `driver_rest` or `vehicle_overlap`) | Dispatcher needs to see why | y |
| Replacement | A new allocation replaces the previous driver and vehicle as one atomic change. If the new pair conflicts, the old allocation stays untouched | No intermediate unallocated state | y |
| Allocating the same pair again | Succeeds with 200 and changes nothing | Idempotent | y |
| Allocation is all-or-nothing | Driver and vehicle are both required in the body; one without the other is 400 | A trip is "A" (allocated) only with both; export columns need both | n |
| Cancel on an already cancelled trip | 200, no change | Idempotent | y |
| Cancel and `updated_at` | Local cancel does not change `updated_at` (AD-004) | Keeps legacy versioning authoritative | y |
| Time-change conflicts after sync | Not detected | Known limitation (AD-004) | y |

**Open questions:** none - all resolved or logged above (required before the spec is confirmed).

---

## User Stories

### P1: Allocate driver and vehicle ⭐ MVP

**User Story**: As a dispatcher, I want to assign a driver and a vehicle to a trip so that the trip is covered without conflicts.

**Why P1**: Core of the challenge and the main source of business-rule and concurrency cases.

**Acceptance Criteria**:

1. WHEN a dispatcher allocates a valid driver and vehicle to a `scheduled` trip with no conflict THEN the system SHALL store the allocation and respond 200 with the trip and its allocation.  <!-- event-driven -->
2. IF the driver has another scheduled trip whose time overlaps the trip THEN the system SHALL respond 409 with reason `driver_overlap` and store nothing.
3. IF the gap between the driver's other scheduled trip and this trip (either order) is less than the minimum rest THEN the system SHALL respond 409 with reason `driver_rest` and store nothing.
4. IF the vehicle has another scheduled trip whose time overlaps the trip THEN the system SHALL respond 409 with reason `vehicle_overlap` and store nothing.
5. WHEN the gap between two trips of the same driver is exactly the minimum rest THEN the system SHALL allow the allocation.
6. WHEN one trip departs at the exact instant another trip of the same vehicle arrives THEN the system SHALL allow the allocation.
7. IF the trip is `cancelled` THEN the system SHALL respond 409 with code `trip_cancelled` and store nothing.
8. WHEN the trip is already allocated and a different valid pair is sent THEN the system SHALL replace the allocation atomically.
9. IF the replacement pair conflicts THEN the system SHALL respond 409 and keep the previous allocation unchanged.
10. WHEN the same driver and vehicle already allocated are sent again THEN the system SHALL respond 200 and change nothing.
11. The system SHALL compare overlap and rest using UTC instants, never local wall-clock times.
12. The system SHALL read the minimum rest from `MIN_REST_HOURS`, defaulting to 8.

**Independent Test**: Create trips A (CBA to GYN) and B (GYN to CBA) for one driver; allocate A, then B with a 7h59 gap (409) and an 8h00 gap (200).

---

### P1: Consistent allocation under concurrency ⭐ MVP

**User Story**: As a dispatcher, I want the rules to hold even when a colleague allocates at the same moment so that we never double-book.

**Why P1**: Explicit grading criterion.

**Acceptance Criteria**:

1. WHEN two requests allocate the same driver to two conflicting trips at the same time THEN the system SHALL accept exactly one and respond 409 to the other.
2. WHEN two requests allocate the same vehicle to two overlapping trips at the same time THEN the system SHALL accept exactly one and respond 409 to the other.
3. WHEN N concurrent requests allocate the same driver to N mutually conflicting trips THEN the system SHALL accept exactly one.
4. WHEN concurrent requests allocate different drivers and vehicles to different trips THEN the system SHALL accept all of them without blocking each other on unrelated rows.
5. WHEN concurrent requests take the same driver and vehicle in opposite order across two trips THEN the system SHALL complete without deadlock.
6. WHEN an allocation and a sync update of the same trip run at the same time THEN the system SHALL serialize them on the trip row and keep a consistent final state.

**Independent Test**: Go test starting 20 goroutines that each allocate the same driver to overlapping trips against a real Postgres; assert one 200 and nineteen 409.

---

### P1: Cancel a trip ⭐ MVP

**User Story**: As a dispatcher, I want to cancel a trip so that its driver and vehicle become free for other trips.

**Why P1**: Challenge requirement; also feeds schedule and export.

**Acceptance Criteria**:

1. WHEN a dispatcher cancels a `scheduled` trip THEN the system SHALL set its status to `cancelled`, clear its driver and vehicle, and respond 200 with the trip.
2. WHEN a trip is cancelled THEN the system SHALL keep it queryable in the daily schedule and the export.
3. WHEN a trip is cancelled THEN the system SHALL allow its former driver and vehicle to be allocated to trips that previously conflicted.
4. WHEN a trip that is already `cancelled` is cancelled again THEN the system SHALL respond 200 and change nothing.
5. IF the trip id is unknown THEN the system SHALL respond 404.
6. WHEN a cancel and an allocate of the same trip run at the same time THEN the system SHALL leave the trip either cancelled with no allocation, or allocated and then cancelled, never cancelled with an allocation.

**Independent Test**: Allocate, cancel, then allocate the same driver to an overlapping trip and get 200.

---

### P2: Request validation

**User Story**: As an API client, I want precise errors so that I can correct a bad request.

**Why P2**: Needed for a usable API; core rules work without it.

**Acceptance Criteria**:

1. IF the body is not valid JSON, or `driver_registration` or `vehicle_prefix` is missing or blank THEN the system SHALL respond 400 with an error body.
2. IF the driver or vehicle does not exist THEN the system SHALL respond 422 with code `driver_not_found` or `vehicle_not_found` and store nothing.
3. IF the driver or the vehicle belongs to a garage different from the trip's garage THEN the system SHALL respond 422 with code `garage_mismatch` and store nothing.
4. IF the trip id is not a valid UUID THEN the system SHALL respond 400; IF it is a valid UUID that does not exist THEN the system SHALL respond 404.

**Independent Test**: Table-driven handler tests, one case per rule.

---

## Edge Cases

- WHEN the trip being allocated is itself the driver's current trip THEN the system SHALL ignore it when looking for conflicts.
- WHEN a driver's other trip is `cancelled` THEN the system SHALL not count it as a conflict.
- WHEN the new trip lies between two existing trips of the driver THEN the system SHALL check the gap to both neighbors.
- WHEN a trip crosses midnight and spans two time zones THEN the system SHALL still compute the gap from UTC instants.
- IF a transaction fails after taking locks THEN the system SHALL roll back and release them, leaving no partial allocation.

---

## Requirement Traceability

| Requirement ID | Story | Phase | Status |
| -------------- | ----- | ----- | ------ |
| ALLOC-01 | P1: Allocate (success) | Design | Pending |
| ALLOC-02 | P1: Allocate (driver overlap) | Design | Pending |
| ALLOC-03 | P1: Allocate (driver rest) | Design | Pending |
| ALLOC-04 | P1: Allocate (vehicle overlap) | Design | Pending |
| ALLOC-05 | P1: Allocate (rest boundary) | Design | Pending |
| ALLOC-06 | P1: Allocate (vehicle boundary) | Design | Pending |
| ALLOC-07 | P1: Allocate (cancelled trip) | Design | Pending |
| ALLOC-08 | P1: Allocate (replace) | Design | Pending |
| ALLOC-09 | P1: Allocate (failed replace keeps old) | Design | Pending |
| ALLOC-10 | P1: Allocate (same pair idempotent) | Design | Pending |
| ALLOC-11 | P1: Allocate (UTC comparison) | Design | Pending |
| ALLOC-12 | P1: Allocate (rest config) | Design | Pending |
| CONC-01 | P1: Concurrency (driver) | Design | Pending |
| CONC-02 | P1: Concurrency (vehicle) | Design | Pending |
| CONC-03 | P1: Concurrency (N-way) | Design | Pending |
| CONC-04 | P1: Concurrency (no false blocking) | Design | Pending |
| CONC-05 | P1: Concurrency (no deadlock) | Design | Pending |
| CONC-06 | P1: Concurrency (sync vs allocate) | Design | Pending |
| CANCEL-01 | P1: Cancel (release) | Design | Pending |
| CANCEL-02 | P1: Cancel (kept in history) | Design | Pending |
| CANCEL-03 | P1: Cancel (frees resources) | Design | Pending |
| CANCEL-04 | P1: Cancel (idempotent) | Design | Pending |
| CANCEL-05 | P1: Cancel (unknown id) | Design | Pending |
| CANCEL-06 | P1: Cancel (vs allocate race) | Design | Pending |
| ALLOCV-01 | P2: Validation (body) | Design | Pending |
| ALLOCV-02 | P2: Validation (unknown driver or vehicle) | Design | Pending |
| ALLOCV-03 | P2: Validation (garage mismatch) | Design | Pending |
| ALLOCV-04 | P2: Validation (trip id) | Design | Pending |

**Coverage:** 28 total, 0 mapped to tasks, 28 unmapped ⚠️

---

## Success Criteria

- [ ] The 20-goroutine test passes repeatedly (run with `-count=20`) with exactly one winner.
- [ ] The 7h59 versus 8h00 rest boundary test passes.
