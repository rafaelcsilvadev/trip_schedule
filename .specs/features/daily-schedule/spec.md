# Daily Schedule Specification

## Problem Statement

Operators need to see, per garage and per day, which trips depart, with local times and allocation. The day must follow the origin terminal's time zone, because a trip that leaves at 23:30 in Cuiabá belongs to that local day even when it is already the next day in UTC.

## Goals

- [ ] `GET /garages/{code}/daily-schedule?date=YYYY-MM-DD` lists exactly the garage's trips whose local departure date matches.
- [ ] Each trip shows origin-local departure, destination-local arrival, status and allocation.

## Out of Scope

| Feature | Reason |
| ------- | ------ |
| Pagination | One garage-day is small; not requested |
| Date ranges | Challenge asks for a single day |
| Filtering by status, driver or line | Not requested |

---

## Assumptions & Open Questions

| Assumption / decision | Chosen default | Rationale | Confirmed? |
| --------------------- | -------------- | --------- | ---------- |
| Day membership | A trip is in day D when its departure instant, converted to the origin terminal zone, falls in `[D 00:00, D+1 00:00)` local | Challenge: departure date in origin zone | y |
| Ordering | By departure instant ascending, ties by `external_id` | Stable and the same order used by the export | n |
| Cancelled trips | Included, with status `cancelled` and no allocation | Challenge: cancelled stays in history; export also lists them | y |
| Response shape | JSON `{garage, date, trips:[{id, external_id, line_code, origin, destination, departure, arrival, status, allocation}]}` with `allocation` `null` or `{driver:{registration,name}, vehicle:{prefix}}` | Everything the challenge asks to show | n |
| Time format in response | `YYYY-MM-DDTHH:MM:SS` local, plus `origin_timezone` and `destination_timezone` fields | Local times without offset need the zone to be unambiguous | n |
| Unknown garage | 404 | Standard | y |
| Missing or invalid `date` | 400; `2026-02-30` is invalid | Standard | y |
| Empty day | 200 with `trips: []` | Not an error | y |
| Status label | `scheduled` or `cancelled` as stored; "pending allocation" is `scheduled` with `allocation: null` | Keeps one source of truth | n |

**Open questions:** none - all resolved or logged above (required before the spec is confirmed).

---

## User Stories

### P1: View a garage's daily schedule ⭐ MVP

**User Story**: As an operator, I want to see a garage's trips for a day so that I can check coverage.

**Why P1**: Challenge requirement and the base for the export.

**Acceptance Criteria**:

1. WHEN a client requests a valid garage and date THEN the system SHALL respond 200 with the garage's trips whose origin-local departure date equals the date.  <!-- event-driven -->
2. The system SHALL show `departure` in the origin terminal's local time and `arrival` in the destination terminal's local time.
3. WHEN a trip departs at 23:30 origin-local and arrives after midnight THEN the system SHALL list it only on the departure date.
4. WHEN a trip departs at 23:30 in a zone behind UTC (its UTC date is the next day) THEN the system SHALL list it on the local date, not the UTC date.
5. WHEN a trip is `cancelled` THEN the system SHALL include it with status `cancelled` and `allocation` null.
6. WHEN a trip is allocated THEN the system SHALL include the driver registration, driver name and vehicle prefix.
7. The system SHALL order trips by departure instant ascending, ties by `external_id`.
8. WHEN the garage has no trips on the date THEN the system SHALL respond 200 with an empty `trips` array.
9. The system SHALL exclude trips of other garages.

**Independent Test**: Seed trips on 23:30 and 00:30 local boundaries in CBA and BSB; request each date and compare.

---

### P2: Request validation

**User Story**: As an API client, I want clear errors for a bad request.

**Why P2**: Usability; the happy path works without it.

**Acceptance Criteria**:

1. IF the garage code does not exist THEN the system SHALL respond 404.
2. IF `date` is missing or is not a real calendar date in `YYYY-MM-DD` THEN the system SHALL respond 400.

**Independent Test**: Handler tests for 404 and 400 cases.

---

## Edge Cases

- WHEN the origin zone differs from the garage's usual zone (BSB vs CBA) THEN the system SHALL still use the trip's origin zone, per trip.
- WHEN a trip's UTC departure is 03:00 on D+1 and the origin is America/Cuiaba (UTC-4) THEN the system SHALL place it on day D at 23:00.
- IF `date` has trailing characters or a different format (`2026-1-5`, `20261205`) THEN the system SHALL respond 400.

---

## Requirement Traceability

| Requirement ID | Story | Phase | Status |
| -------------- | ----- | ----- | ------ |
| SCHED-01 | P1: Daily schedule (day filter) | Design | Pending |
| SCHED-02 | P1: Daily schedule (local times) | Design | Pending |
| SCHED-03 | P1: Daily schedule (midnight crossing) | Design | Pending |
| SCHED-04 | P1: Daily schedule (origin zone day) | Design | Pending |
| SCHED-05 | P1: Daily schedule (cancelled) | Design | Pending |
| SCHED-06 | P1: Daily schedule (allocation) | Design | Pending |
| SCHED-07 | P1: Daily schedule (ordering) | Design | Pending |
| SCHED-08 | P1: Daily schedule (empty day) | Design | Pending |
| SCHED-09 | P1: Daily schedule (garage isolation) | Design | Pending |
| SCHEDV-01 | P2: Validation (garage 404) | Design | Pending |
| SCHEDV-02 | P2: Validation (date 400) | Design | Pending |

**Coverage:** 11 total, 0 mapped to tasks, 11 unmapped ⚠️

---

## Success Criteria

- [ ] A trip leaving CBA at 23:30 local appears on its local date and not on the next one.
- [ ] Cancelled trips appear with no allocation.
