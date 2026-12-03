# Trip Sync Specification

## Problem Statement

The legacy operational system registers trips and pushes them to this service in batches through `POST /sync/trips`. Batches are resent and arrive out of order, and one bad trip must not block the others. The service must store each trip exactly once, keep the newest version, and report per-item results.

## Goals

- [ ] Resending any batch produces zero duplicate trips (unique by `external_id`).
- [ ] An older `updated_at` never overwrites a newer one.
- [ ] One invalid item never blocks the rest of the batch, and the response names each failure and its reason.

## Out of Scope

| Feature | Reason |
| ------- | ------ |
| CRUD endpoints for garages, drivers, vehicles, terminals | Challenge allows seed/migration only |
| Authentication, rate limiting | Not requested; internal legacy integration |
| Deleting trips | Challenge only has `cancelled` |
| Batch-level atomicity (all-or-nothing) | Challenge requires partial success |

---

## Assumptions & Open Questions

| Assumption / decision | Chosen default | Rationale | Confirmed? |
| --------------------- | -------------- | --------- | ---------- |
| Upsert key | `external_id` | Only stable id the legacy sends | y |
| Version rule | Apply only if incoming `updated_at` > stored; equal is `unchanged`, older is `stale` | Idempotent resend and out-of-order safety (AD-004) | y |
| Newer update on an allocated trip | Always applied; `cancelled` releases driver and vehicle | Legacy owns trip data (AD-004) | y |
| `departure`/`arrival` format | Naive local `YYYY-MM-DDTHH:MM:SS`, interpreted in the origin / destination terminal zone. A value with `Z` or an offset is rejected | Challenge says local time of each terminal; an offset would contradict it | n |
| `updated_at` format | RFC 3339 with offset or `Z`, converted to UTC | Example uses `Z` | n |
| Field limits | `external_id` 1-12 chars, `line_code` 1-6, `garage_code` 1-6, terminals exactly 3 letters, all non-empty after trim | Fixed-width export has 12/6/6/3 columns | y |
| Time order | `arrival` instant must be after `departure` instant | A trip cannot arrive before it leaves | n |
| `origin` equal to `destination` | Rejected | Not a trip | n |
| Unknown `garage_code` or terminal | Item fails; nothing is created | No cadastro endpoints exist, reference data comes from seed | y |
| `garage_code` change on resend | Applied when newer, like any other field | Legacy owns trip data | n |
| Batch size | Reject with 400 when `trips` is missing, empty or over 1000 items | Bounds work per request | n |
| Duplicate `external_id` inside one batch | Items are processed in order; each is judged by the version rule | Same rule covers it, no special case | y |
| HTTP status for a mixed batch | 200 with per-item outcomes. 400 only for an unparseable body or invalid batch envelope | Failures are data, not a request error | y |
| Per-item atomicity | Each item runs in its own transaction | One failure must not roll back others | y |
| Wall time that does not exist or repeats at a DST change | Use Go `time.ParseInLocation` behavior | Brazil has no DST since 2019; Go resolves it deterministically | n |

**Open questions:** none - all resolved or logged above (required before the spec is confirmed).

---

## User Stories

### P1: Idempotent batch upsert ⭐ MVP

**User Story**: As the legacy system, I want to send trips in batches and resend them safely so that the service always holds one current copy of each trip.

**Why P1**: Every other feature reads data this endpoint writes.

**Acceptance Criteria**:

1. WHEN a batch contains a trip whose `external_id` is unknown THEN the system SHALL create the trip and report outcome `created` for that item.  <!-- event-driven -->
2. WHEN a batch contains a trip whose `external_id` exists and whose `updated_at` is later than the stored value THEN the system SHALL overwrite the stored trip data and report `updated`.
3. WHEN a batch contains a trip whose `external_id` exists and whose `updated_at` equals the stored value THEN the system SHALL leave the trip unchanged and report `unchanged`.
4. WHEN a batch contains a trip whose `updated_at` is earlier than the stored value THEN the system SHALL leave the trip unchanged and report `stale`.
5. WHEN the same batch is sent twice THEN the system SHALL hold exactly one row per `external_id` after the second call.
6. WHEN two requests carry the same new `external_id` at the same time THEN the system SHALL create one row and report the other item as `unchanged` or `updated` by the version rule.
7. The system SHALL store `departure` and `arrival` as UTC instants converted from the origin and destination terminal zones.
8. WHEN a trip with an existing allocation is updated by a newer version with status `cancelled` THEN the system SHALL release its driver and vehicle.

**Independent Test**: POST a batch, POST it again, then POST an older version; query the database and see one row with the newest data.

---

### P1: Partial failure reporting ⭐ MVP

**User Story**: As the legacy system, I want to know which trips failed and why so that I can fix and resend only those.

**Why P1**: Challenge requires it explicitly.

**Acceptance Criteria**:

1. WHEN a batch contains invalid items THEN the system SHALL process every valid item and respond 200.
2. IF an item fails validation THEN the system SHALL report outcome `failed` with its zero-based `index`, its `external_id` when present, and a list of `{field, message}` errors.
3. The system SHALL return a `summary` with counts for `received`, `created`, `updated`, `unchanged`, `stale` and `failed`, where the outcome counts add up to `received`.
4. IF the request body is not valid JSON, or `trips` is missing, empty, or has more than 1000 items THEN the system SHALL respond 400 with an error body and write nothing.

**Independent Test**: Send three trips with one unknown terminal; two are stored, one is `failed` with a field-level reason.

---

### P2: Field validation

**User Story**: As the legacy system, I want clear validation so that malformed trips never reach the schedule.

**Why P2**: Needed for correct data, but the upsert works without rich messages.

**Acceptance Criteria**:

1. IF `external_id`, `garage_code`, `line_code`, `origin`, `destination`, `departure`, `arrival`, `status` or `updated_at` is missing or blank THEN the system SHALL fail the item with an error on that field.
2. IF a field exceeds its limit (`external_id` 12, `line_code` 6, `garage_code` 6) or a terminal code is not exactly 3 letters THEN the system SHALL fail the item with an error on that field.
3. IF `garage_code`, `origin` or `destination` does not exist in reference data THEN the system SHALL fail the item with an error on that field.
4. IF `status` is not `scheduled` or `cancelled` THEN the system SHALL fail the item with an error on `status`.
5. IF `departure` or `arrival` is not naive local `YYYY-MM-DDTHH:MM:SS` THEN the system SHALL fail the item with an error on that field.
6. IF the arrival instant is not after the departure instant THEN the system SHALL fail the item with an error on `arrival`.
7. IF `origin` equals `destination` THEN the system SHALL fail the item with an error on `destination`.
8. IF `updated_at` is not a valid RFC 3339 timestamp THEN the system SHALL fail the item with an error on `updated_at`.

**Independent Test**: Table-driven validator test, one case per rule.

---

## Edge Cases

- WHEN a trip crosses midnight or crosses time zones (CBA to GYN) THEN the system SHALL store the correct UTC instants (20:00 at UTC-4 is 00:00 UTC next day).
- WHEN a newer version arrives before the first version THEN the system SHALL keep the newer one and report the older, when it arrives later, as `stale`.
- WHEN the same trip is cancelled by sync and then an older `scheduled` version arrives THEN the system SHALL keep it cancelled.
- WHEN a sync updates `departure`/`arrival` of an allocated trip THEN the system SHALL apply it without re-checking conflicts (known limitation, AD-004).
- IF the database is unavailable for one item THEN the system SHALL report that item `failed` with message `internal error` and continue.

---

## Requirement Traceability

| Requirement ID | Story | Phase | Status |
| -------------- | ----- | ----- | ------ |
| SYNC-01 | P1: Idempotent batch upsert (create) | Design | Pending |
| SYNC-02 | P1: Idempotent batch upsert (newer wins) | Design | Pending |
| SYNC-03 | P1: Idempotent batch upsert (equal is unchanged) | Design | Pending |
| SYNC-04 | P1: Idempotent batch upsert (older is stale) | Design | Pending |
| SYNC-05 | P1: Idempotent batch upsert (resend, no duplicates) | Design | Pending |
| SYNC-06 | P1: Idempotent batch upsert (concurrent same id) | Design | Pending |
| SYNC-07 | P1: Idempotent batch upsert (UTC storage) | Design | Pending |
| SYNC-08 | P1: Idempotent batch upsert (cancel releases) | Design | Pending |
| SYNC-09 | P1: Partial failure (process rest, 200) | Design | Pending |
| SYNC-10 | P1: Partial failure (item error shape) | Design | Pending |
| SYNC-11 | P1: Partial failure (summary) | Design | Pending |
| SYNC-12 | P1: Partial failure (envelope 400) | Design | Pending |
| SYNC-13 | P2: Field validation (required) | Design | Pending |
| SYNC-14 | P2: Field validation (limits, terminal format) | Design | Pending |
| SYNC-15 | P2: Field validation (reference data) | Design | Pending |
| SYNC-16 | P2: Field validation (status enum) | Design | Pending |
| SYNC-17 | P2: Field validation (local time format) | Design | Pending |
| SYNC-18 | P2: Field validation (arrival after departure) | Design | Pending |
| SYNC-19 | P2: Field validation (origin differs) | Design | Pending |
| SYNC-20 | P2: Field validation (updated_at format) | Design | Pending |

**Coverage:** 20 total, 0 mapped to tasks, 20 unmapped ⚠️

---

## Success Criteria

- [ ] Sending the example payload twice leaves one row and the second response shows `unchanged`.
- [ ] Sending a batch with one invalid trip stores the others and names the bad one with a reason.
