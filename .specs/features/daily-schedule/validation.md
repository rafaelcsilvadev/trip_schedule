# Daily Schedule Validation

## Validation: daily-schedule - PASS

**Date**: 2026-12-03
**Spec**: `.specs/features/daily-schedule/spec.md`
**Diff range**: `925a79e..2171d95` (main; schedule surface: T7, T19, T20)
**Verifier**: independent sub-agent (author ≠ verifier)

---

## Task Completion

| Task | Status | Notes |
| ---- | ------ | ----- |
| T7 Time zone conversion | ✅ Done | `830e1a3` |
| T19 Schedule repository | ✅ Done | `8e6f848`. Heading in tasks.md lacks ✅ although every box is checked |
| T20 Schedule service and handler | ✅ Done | `c714239` |

---

## Spec-Anchored Acceptance Criteria

| Criterion | Spec-defined outcome | `file:line` + assertion | Result |
| --------- | -------------------- | ----------------------- | ------ |
| SCHED-01 origin-local day filter | 200, only that day | `tests/api_schedule_test.go:120` - `!equalStrings(ids, ["TODAY"])` (yesterday and tomorrow excluded) | ✅ PASS |
| SCHED-02 local times per terminal | departure origin-local, arrival destination-local | `tests/api_schedule_test.go:153` - `Departure != "2026-03-10T07:00:00" \|\| Arrival != "2026-03-10T11:00:00"`; `:156` zone names | ✅ PASS |
| SCHED-03 23:30 crossing midnight | listed only on departure date | `tests/api_schedule_test.go:173` - `["LATE"]`; `:179-182` next and previous dates empty | ✅ PASS |
| SCHED-04 local date, not UTC date | local date | `tests/api_schedule_test.go:176` - `Departure != "2026-03-10T23:30:00"` (UTC is 03-11) | ✅ PASS |
| SCHED-05 cancelled included, null allocation | status `cancelled`, `allocation` null | `tests/api_schedule_test.go:225` - `cancelled.Status != "cancelled" \|\| cancelled.Allocation != nil` | ✅ PASS |
| SCHED-06 allocation shown | registration, name, prefix | `tests/api_schedule_test.go:217-219` - `Registration != "12345" \|\| Name != "Carlos Almeida" \|\| Prefix != "40512"` | ✅ PASS |
| SCHED-07 order by departure, ties by `external_id` | `EARLIER, A, B, LATER` | `tests/api_schedule_test.go:243` - `!equalStrings(ids, ["EARLIER","A","B","LATER"])` | ✅ PASS |
| SCHED-08 empty day | 200, `trips: []` | `tests/api_schedule_test.go:136` - `body.Trips == nil \|\| len(body.Trips) != 0` | ✅ PASS |
| SCHED-09 other garages excluded | excluded | `tests/api_schedule_test.go:120` (`OTHER-GARAGE` seeded on the same day and absent) | ✅ PASS |
| SCHEDV-01 unknown garage | 404 | `tests/api_schedule_test.go:252` - `status != http.StatusNotFound` | ✅ PASS |
| SCHEDV-02 missing or invalid date | 400 | `tests/api_schedule_test.go:261-262` (`""`, `date=`, `2026-02-30`, `2026-1-5`, `20261205`, trailing chars) | ✅ PASS |

**Status**: ✅ All 11 ACs covered, asserted values match the spec.

---

## Discrimination Sensor

Isolated scratch: temporary `git worktree` under the session scratchpad, removed after the run. Baseline `git status --porcelain` empty before and after (match).

| Mutation | File:line | Description | Killed? |
| -------- | --------- | ----------- | ------- |
| E1 | `internal/service/schedule.go:113` | day filter uses the destination zone instead of the origin zone | ✅ Killed (`TestAPIScheduleLateNightTripLandsOnLocalDepartureDate`, `TestAPIScheduleUsesEachTripsOriginZone`, `TestAPIExportSameTripsAsSchedule`) |

**Sensor depth**: lightweight (1 mutation on the highest-risk rule, origin-zone day membership).
**Sensor result**: 1/1 killed.

---

## Code Quality

| Principle | Status |
| --------- | ------ |
| Minimum code | ✅ |
| Surgical changes | ✅ |
| No scope creep | ✅ |
| Matches patterns | ✅ |
| Spec-anchored outcome check | ✅ |
| Per-layer Coverage Expectation (route happy + edge + error) | ✅ |
| Every test maps to a spec requirement | ✅ |
| Documented guidelines followed: `CLAUDE.md`, tasks.md matrix | ✅ |

Note: design.md says `domain` sorts the rows; the code relies on the SQL `ORDER BY t.departure, t.external_id` (`internal/repository/schedule.go:56`) and does not sort again. This is correct and simpler. It is a small design drift, not a defect.

---

## Edge Cases

- [x] Origin zone differs from the garage's usual zone (BSB vs CBA): `tests/api_schedule_test.go:193-196`.
- [x] UTC 03:00 on D+1 from America/Cuiaba lands on day D: `tests/api_schedule_test.go:173-176`; `internal/domain/tz_test.go:68`.
- [x] Trailing characters or other formats give 400: `tests/api_schedule_test.go:261`.

---

## Gate Check

- **Gate command**: `go build ./... && go vet ./... && go test -race ./...` with `TEST_DATABASE_URL` against the compose Postgres.
- **Result**: 190 passed, 0 failed, 0 skipped (repo-wide, includes subtests).
- **Test count before feature**: 0 (greenfield). **After**: 190 repo-wide.
- **Skipped tests**: none.

---

## Requirement Traceability Update

| Requirement | Previous Status | New Status |
| ----------- | --------------- | ---------- |
| SCHED-01 to SCHED-09 | Done | ✅ Verified |
| SCHEDV-01, SCHEDV-02 | Done | ✅ Verified |

---

## Summary

**Overall**: ✅ Ready

**Spec-anchored check**: 11/11 ACs matched spec outcome.
**Sensor**: 1/1 mutations killed.
**Gate**: 190 passed.

**What works**: origin-zone day membership, per-terminal local times with zone names, cancelled and allocation shape, stable order, 404/400.

**Issues found**: none blocking. Small design drift on where sorting happens.

**Next steps**: none.
