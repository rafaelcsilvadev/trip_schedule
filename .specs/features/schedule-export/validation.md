# Schedule Export Validation

## Validation: schedule-export - PASS

**Date**: 2026-12-03
**Spec**: `.specs/features/schedule-export/spec.md`
**Diff range**: `925a79e..0e7448d` (main; export surface: T10 `c3d07d9`, T21 `440d7e8`, fix `2d6c744`)
**Verifier**: independent sub-agent (author ≠ verifier), re-verification after fix round 1

This re-verification replaces the earlier FAIL report. Fix `2d6c744` resolved both gaps from that run. The mixed-day test now has distinct footer counts (4 details, 2 cancelled, 1 pending), and the 404 and 400 tests now assert the JSON error body. All 13 ACs trace to exact assertions, all 8 mutants were killed, and the gate is green.

---

## Task Completion

| Task | Status | Notes |
| ---- | ------ | ----- |
| T10 Fixed-width formatter | ✅ Done | `c3d07d9` |
| T21 Export service and handler | ✅ Done | `440d7e8`; route wired at `cmd/api/main.go:95` with `time.Now` |
| Fix 1 + Fix 2 (previous validation) | ✅ Done | `2d6c744` (tests only) |

---

## Spec-Anchored Acceptance Criteria

| Criterion | Spec-defined outcome | `file:line` + assertion | Result |
| --------- | -------------------- | ----------------------- | ------ |
| EXPORT-01 header, details, footer | 200; header, one detail per trip, footer, in that order | `tests/api_export_test.go:76` - `status != http.StatusOK`; `:96` - `len(lines) != len(want)`; `:100` - `lines[i] != want[i]` over header, 4 details, footer (`:87-94`) | ✅ PASS |
| EXPORT-02 80 chars per line | `len == 80`, excluding `\n` | `tests/api_export_test.go:45` - `len(l) != 80` (every API test goes through `exportLines`); `internal/domain/fixedwidth_test.go:195` - `len(ExportDetailLine(d)) != 80` for allocated, cancelled, pending and full-width details | ✅ PASS |
| EXPORT-03 every line ends with `\n` | last line terminated | `tests/api_export_test.go:40` - `!strings.HasSuffix(body, "\n")`; inner lines are proven by the split at `:43` plus the 80-char check | ✅ PASS |
| EXPORT-04 header layout | `1`, garage (6), `YYYYMMDD`, UTC `YYYYMMDDhhmmss`, spaces to 80 | `internal/domain/fixedwidth_test.go:53` - `got != "1"+"GAR01 "+"20260105"+"20261203140509"+51 spaces`; `:65` - `got[15:29] != "20261204033000"` (non-UTC input converted to UTC); `tests/api_export_test.go:88` | ✅ PASS |
| EXPORT-05 detail layout | positions 1-80 as specified | `internal/domain/fixedwidth_test.go:44` - `got != pdfDetailLine` (PDF example byte for byte); `:109` per-column padding; `tests/api_export_test.go:89-92` exact lines | ✅ PASS |
| EXPORT-06 footer layout | `9`, detail count, cancelled count, pending count, spaces | `tests/api_export_test.go:93` - `pad("9000004000002000001")` (4 details, 2 cancelled, 1 pending: all three distinct); `internal/domain/fixedwidth_test.go:73` - `ExportFooterLine(12,3,4)` exact | ✅ PASS |
| EXPORT-07 order and 1-based sequence | departure ascending, ties by `external_id`, numbered from 1 | `tests/api_export_test.go:89-92` - sequences `000001..000004`, seeded out of order (B before A); `:133` and `:137` - tie at the same departure ordered `A`, `B` | ✅ PASS |
| EXPORT-08 same trips as schedule | same set and order as daily schedule, cancelled included | `tests/api_export_test.go:129` - `len(details) != len(schedule.Trips) \|\| != 3`; `:133` - `got != tr.ExternalID`; origin-local day rule via `LATE` / `NEXT-DAY` / `OTHER-GARAGE` seeds (`:116-120`); cancelled included at `:91-92` | ✅ PASS |
| EXPORT-09 no allocation | `00000000` and six spaces | `internal/domain/fixedwidth_test.go:123` - `got[55:63] != "00000000"`; `:126` - `got[63:69] != "      "`; `tests/api_export_test.go:90` | ✅ PASS |
| EXPORT-10 status `C`/`A`/`P` | exact letter at position 70 | `internal/domain/fixedwidth_test.go:152` - `ExportDetailLine(d)[69] != c.want` for A, P, C; `tests/api_export_test.go:89-92` | ✅ PASS |
| EXPORT-11 empty day | 200, header plus footer with `000000` counts | `tests/api_export_test.go:164` - `status != http.StatusOK`; `:169` - `len(lines) != 2 \|\| lines[1] != pad("9000000000000000000")` | ✅ PASS |
| EXPORTV-01 unknown garage | 404 with a JSON error body | `tests/api_export_test.go:198` - `status != http.StatusNotFound`; `:201` → `:177` - Content-Type prefix `application/json`, `:188` - `env.Error.Code != "garage_not_found"` | ✅ PASS |
| EXPORTV-02 bad or missing date | 400 with a JSON error body | `tests/api_export_test.go:210` - `status != http.StatusBadRequest` for `""`, `date=`, `2026-02-30`, `2026-1-5`, `20261205`; `:213` - content type and `code == "invalid_date"` | ✅ PASS |

**Status**: ✅ All 13 ACs covered with spec-anchored assertions. No spec-precision gaps. The spec says only "a JSON error body" for EXPORTV; the tests assert more (content type and error code), which is consistent with the shared error envelope.

Download headers (an assumption, not an AC): `tests/api_export_test.go:79` asserts `text/plain; charset=utf-8` and `:82` asserts `attachment; filename="GAR01_20260310.txt"`.

---

## Discrimination Sensor

Isolated scratch: `git worktree add --detach <scratchpad>/wt HEAD`, removed with `git worktree remove --force` afterwards. Each mutant was applied, tested with `go test -count=1 ./internal/domain/... ./internal/service/... ./tests/...`, then reverted before the next one. The real tree's `git status --porcelain` was the same before and after: only the expected untracked `.specs` files.

| Mutation | File:line | Description | Killed? |
| -------- | --------- | ----------- | ------- |
| M1 | `internal/service/export.go:54,56` | footer counters swapped (`C` adds to pending, `P` adds to cancelled); survived in the previous run | ✅ Killed (`TestAPIExportMixedDay`) |
| M2 | `internal/service/export.go:36` | sequence `i + 1` → `i` (0-based) | ✅ Killed (`TestAPIExportMixedDay`) |
| M3 | `internal/domain/fixedwidth.go:51` | arrival rendered in `OriginTZ` instead of `DestinationTZ` | ✅ Killed (`TestExportDetailMatchesPDFExample`, `TestExportDetailUsesEachTerminalZone`, `TestAPIExportCrossZoneTimes`) |
| M4 | `internal/repository/schedule.go:56` | tie-break `external_id` → `external_id DESC` | ✅ Killed (`TestAPIExportSameTripsAsSchedule`, plus schedule tests) |
| M5 | `internal/domain/fixedwidth.go:64` | cancelled branch disabled (cancelled becomes `P`) | ✅ Killed (`TestExportDetailStatus`, `TestAPIExportMixedDay`) |
| M6 | `internal/domain/fixedwidth.go:39` | header generation time not converted to UTC | ✅ Killed (`TestExportHeaderGeneratedAtIsUTC`) |
| M7 | `internal/service/export.go:62` | `\n` after the footer removed | ✅ Killed (all 4 export API tests that read a body) |
| M8 | `internal/domain/fixedwidth.go:10` | record width 80 → 79 | ✅ Killed (10 tests across domain and API) |

**Sensor depth**: lightweight+ (8 behavior-level mutations; export is not a P0 path).
**Sensor result**: 8/8 killed - PASS ✅

---

## Code Quality

| Principle | Status |
| --------- | ------ |
| Minimum code | ✅ |
| Surgical changes | ✅ (`2d6c744` touches only `tests/api_export_test.go`) |
| No scope creep | ✅ |
| Matches patterns | ✅ |
| Spec-anchored outcome check (asserted values match spec) | ✅ |
| Per-layer Coverage Expectation met (domain 1:1 ACs; route happy + edge + error) | ✅ |
| Every test maps to a spec requirement | ✅ |
| Documented guidelines followed: `CLAUDE.md`, `.specs/features/api/tasks.md` coverage matrix | ✅ |

Note (not a defect): `internal/service/export.go:52` counts by reading byte 69 of the rendered line. This couples counting to the layout. Deciding from `row.Status` and the allocation would read more clearly. The behavior is correct and M1 proves the tests now pin it.

---

## Edge Cases

- [x] External id shorter than 12 is space-padded: `internal/domain/fixedwidth_test.go:103`.
- [x] Registration `12345` → `00012345`: `internal/domain/fixedwidth_test.go:44` (PDF line); `tests/api_export_test.go:89`.
- [x] Prefix `40512` space-padded: `internal/domain/fixedwidth_test.go:44`; `tests/api_export_test.go:89`.
- [x] Departure in origin zone, arrival in destination zone: `tests/api_export_test.go:151,154`; `internal/domain/fixedwidth_test.go:171,174`.
- [x] `2026-01-05` → `20260105`: `internal/domain/fixedwidth_test.go:53`.
- [x] Lines stay 80 at maximum field width: `internal/domain/fixedwidth_test.go:195`. Multi-byte input cannot reach the builder, because fields are ASCII by construction and `len` counts bytes.

---

## Gate Check

- **Gate command**: `go build ./... && go vet ./... && go test -race -count=1 ./...` with `TEST_DATABASE_URL=postgres://trip:trip@localhost:5432/trip_schedule?sslmode=disable` (compose Postgres).
- **Result**: exit 0. 197 passed, 0 failed, 0 skipped (repo-wide, subtests included).
- **Export API tests**: 6 (`TestAPIExport*`), all pass.
- **Test count before feature**: 0 (greenfield). **After**: 197 repo-wide (190 at the previous validation; later commits added tests without removing any).
- **Skipped tests**: none.
- **Failures**: none.

---

## Fix Plans

None. Both fixes from the previous run are confirmed:

- Fix 1 (footer counts): `tests/api_export_test.go:72-73,93` adds a second cancelled trip, and the footer is `9000004000002000001`. M1 is now killed.
- Fix 2 (error body): `tests/api_export_test.go:175-191` adds `assertErrorBody`, used at `:201` and `:213`.

---

## Requirement Traceability Update

| Requirement | Previous Status | New Status |
| ----------- | --------------- | ---------- |
| EXPORT-01 to EXPORT-11 | Done (EXPORT-06 Needs Fix) | ✅ Verified |
| EXPORTV-01, EXPORTV-02 | Needs Fix | ✅ Verified |

---

## Summary

**Overall**: ✅ Ready

**Spec-anchored check**: 13/13 ACs matched the spec outcome. 0 spec-precision gaps.
**Sensor**: 8/8 mutations killed.
**Gate**: 197 passed, 0 failed.

**What works**: byte-exact PDF detail line, 80-char lines with a trailing `\n`, exact header, detail and footer layout, footer counts with distinct values, 1-based sequence, departure and tie ordering, per-terminal zones, same selection as the schedule, empty day, download headers, and 404/400 JSON error bodies.

**Issues found**: none.

**Next steps**: none for this feature. Three spec assumptions (line terminator, response headers, empty day) are still marked unconfirmed (`n`) in `spec.md`. The implementation follows them, so this is an informational note for the user only.
