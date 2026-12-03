# Schedule Export (Fixed-Width File) Specification

## Problem Statement

A downstream system reads the garage's daily schedule as a fixed-width text file. Every line must be exactly 80 characters with fields in exact positions, so one off-by-one column breaks the consumer.

## Goals

- [ ] `GET /garages/{code}/export?date=YYYY-MM-DD` returns a file with header, one detail line per trip, and footer, all 80 characters.
- [ ] The trips and their order match the daily schedule for the same garage and date.

## Out of Scope

| Feature | Reason |
| ------- | ------ |
| Other file layouts or formats (CSV, JSON export) | Challenge defines one layout |
| File storage or download history | The response is generated on demand |
| Character-set transliteration of non-ASCII names | The file holds only codes, digits and ASCII; no names are exported |

---

## Assumptions & Open Questions

| Assumption / decision | Chosen default | Rationale | Confirmed? |
| --------------------- | -------------- | --------- | ---------- |
| Same selection as schedule | Reuses the daily-schedule query (origin-local day, same order) | Challenge: "as mesmas viagens da escala do dia" | y |
| Line terminator | Every line, including the last, ends with `\n`. The 80-character count excludes `\n` | Challenge: "quebra de linha: \n"; consumers usually expect a terminated last line | n |
| Response | 200, `Content-Type: text/plain; charset=utf-8`, `Content-Disposition: attachment; filename="<garage>_<yyyymmdd>.txt"` | A file download | n |
| Generation timestamp | Current UTC time at request, `YYYYMMDDhhmmss`, from an injectable clock | Header field; clock injection makes it testable | y |
| Numeric fields | Right-aligned, left-padded with `0` | Challenge | y |
| Alphanumeric fields | Left-aligned, right-padded with spaces | Challenge | y |
| Detail `sequence` | 1-based position in file order, 6 digits | Challenge | y |
| Status code `A` / `P` / `C` | `C` when status is `cancelled`; else `A` when a driver and vehicle are allocated; else `P` | Challenge | y |
| Cancelled trip allocation fields | Zeros for registration and spaces for prefix, because cancellation clears the allocation | Cancel releases driver and vehicle | y |
| Value longer than its field | Cannot occur: sync rejects `external_id` over 12, `line_code` over 6, `garage_code` over 6; driver registration is at most 8 digits; vehicle prefix at most 6 | Limits enforced at the source | y |
| Footer counts | `lines of detail` = number of trips; `cancelled` = trips with `C`; `pending` = trips with `P` | Challenge | y |
| Empty day | File with header and footer only, counts `000000` | Valid and predictable for the consumer | n |
| Validation errors | Same as daily schedule: 404 unknown garage, 400 bad or missing date | Consistency | y |
| Header record type and footer record type | Literal `1` and `9`; detail `2` | Challenge | y |

**Open questions:** none - all resolved or logged above (required before the spec is confirmed).

---

## User Stories

### P1: Export the day as an 80-column file ⭐ MVP

**User Story**: As a downstream system, I want a fixed-width file of the day's trips so that I can load it without parsing JSON.

**Why P1**: Challenge requirement; strict layout makes it a precise, testable deliverable.

**Acceptance Criteria**:

1. WHEN a client requests a valid garage and date THEN the system SHALL respond 200 with a text file made of one header line, one detail line per trip, and one footer line, in that order.  <!-- event-driven -->
2. The system SHALL make every line exactly 80 characters long, excluding the `\n` terminator.
3. The system SHALL end every line, including the last, with `\n`.
4. The system SHALL write the header as: position 1 `1`; 2-7 garage code (alphanumeric, 6); 8-15 schedule date `YYYYMMDD` (numeric, 8); 16-29 generation time in UTC `YYYYMMDDhhmmss` (numeric, 14); 30-80 spaces.
5. The system SHALL write each detail as: 1 `2`; 2-7 sequence (numeric, 6); 8-19 external id (alphanumeric, 12); 20-25 line code (alphanumeric, 6); 26-28 origin (3); 29-31 destination (3); 32-43 departure in origin-local time `YYYYMMDDhhmm` (numeric, 12); 44-55 arrival in destination-local time `YYYYMMDDhhmm` (numeric, 12); 56-63 driver registration (numeric, 8); 64-69 vehicle prefix (alphanumeric, 6); 70 status; 71-80 spaces.
6. The system SHALL write the footer as: 1 `9`; 2-7 detail line count (numeric, 6); 8-13 cancelled count (numeric, 6); 14-19 pending-allocation count (numeric, 6); 20-80 spaces.
7. The system SHALL order detail lines by departure instant ascending, ties by `external_id`, and number them from 1.
8. The system SHALL include the same trips as the daily schedule for the same garage and date, including cancelled ones.
9. WHEN a trip has no allocation THEN the system SHALL write `00000000` as registration and six spaces as vehicle prefix.
10. WHEN a trip is `cancelled` THEN the system SHALL write `C` in position 70; WHEN it is scheduled with a driver and vehicle THEN `A`; WHEN it is scheduled without allocation THEN `P`.
11. WHEN the garage has no trips on the date THEN the system SHALL respond 200 with a header and a footer whose counts are `000000`.

**Independent Test**: Generate the file for the PDF's sample trip and compare the detail line byte by byte with the PDF example.

---

### P2: Request validation

**User Story**: As an API client, I want the same clear errors as the schedule endpoint.

**Why P2**: Usability; the file works without it.

**Acceptance Criteria**:

1. IF the garage code does not exist THEN the system SHALL respond 404 with a JSON error body.
2. IF `date` is missing or is not a real calendar date in `YYYY-MM-DD` THEN the system SHALL respond 400 with a JSON error body.

**Independent Test**: Handler tests for 404 and 400.

---

## Edge Cases

- WHEN the external id is shorter than 12 characters THEN the system SHALL pad it with spaces on the right.
- WHEN the driver registration has fewer than 8 digits (`12345`) THEN the system SHALL left-pad it with zeros (`00012345`).
- WHEN the vehicle prefix has fewer than 6 characters (`40512`) THEN the system SHALL pad it with spaces on the right.
- WHEN a trip crosses time zones THEN the system SHALL write departure in the origin zone and arrival in the destination zone, never the same zone for both.
- WHEN the schedule date is `2026-01-05` THEN the system SHALL write `20260105` in the header.
- WHEN a field contains multi-byte characters THEN the system SHALL not produce a line of length other than 80 characters (fields are ASCII by construction).

---

## Requirement Traceability

| Requirement ID | Story | Phase | Status |
| -------------- | ----- | ----- | ------ |
| EXPORT-01 | P1: Export (structure) | Design | Pending |
| EXPORT-02 | P1: Export (80 chars) | Design | Pending |
| EXPORT-03 | P1: Export (line terminator) | Design | Pending |
| EXPORT-04 | P1: Export (header layout) | Design | Pending |
| EXPORT-05 | P1: Export (detail layout) | Design | Pending |
| EXPORT-06 | P1: Export (footer layout) | Design | Pending |
| EXPORT-07 | P1: Export (ordering and sequence) | Design | Pending |
| EXPORT-08 | P1: Export (same trips as schedule) | Design | Pending |
| EXPORT-09 | P1: Export (no allocation fields) | Design | Pending |
| EXPORT-10 | P1: Export (status code) | Design | Pending |
| EXPORT-11 | P1: Export (empty day) | Design | Pending |
| EXPORTV-01 | P2: Validation (garage 404) | Design | Pending |
| EXPORTV-02 | P2: Validation (date 400) | Design | Pending |

**Coverage:** 13 total, 0 mapped to tasks, 13 unmapped ⚠️

---

## Success Criteria

- [ ] The detail line for the PDF's sample trip equals the PDF's example line.
- [ ] A test asserts `len(line) == 80` for every line of a mixed export (allocated, pending, cancelled).
