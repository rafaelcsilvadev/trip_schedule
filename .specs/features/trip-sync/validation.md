# Trip Sync Validation

## Validation: trip-sync - PASS

**Date**: 2026-12-03
**Spec**: `.specs/features/trip-sync/spec.md`
**Diff range**: `925a79e..2171d95` (main; sync surface: T7, T8, T11, T12, T13)
**Verifier**: independent sub-agent (author ≠ verifier)

---

## Task Completion

| Task | Status | Notes |
| ---- | ------ | ----- |
| T7 Time zone conversion | ✅ Done | `830e1a3` |
| T8 Trip validation | ✅ Done | `4f91d02` |
| T11 Sync repository | ✅ Done | `cd3e7e0` |
| T12 Sync service | ✅ Done | `5ed89cb` |
| T13 Sync handler | ✅ Done | `302c2b4` |

---

## Spec-Anchored Acceptance Criteria

| Criterion | Spec-defined outcome | `file:line` + assertion | Result |
| --------- | -------------------- | ----------------------- | ------ |
| SYNC-01 unknown id is created | outcome `created`, row exists | `tests/repository_trips_test.go:42` - `got != repository.OutcomeCreated`; `tests/api_sync_test.go:100` - `first.Results[0].Outcome != "created"` | ✅ PASS |
| SYNC-02 newer overwrites | outcome `updated`, data replaced | `tests/repository_trips_test.go:63` - `got != OutcomeUpdated`; `:71` - `line != "L200" \|\| !upd.Equal(next.UpdatedAt)` | ✅ PASS |
| SYNC-03 equal is unchanged | outcome `unchanged`, data kept | `tests/repository_trips_test.go:85` - `got != OutcomeUnchanged`; `:93` - `n != 1 \|\| line != "L100"` | ✅ PASS |
| SYNC-04 older is stale | outcome `stale`, data kept | `tests/repository_trips_test.go:108` - `got != OutcomeStale`; `:115` - `status != StatusCancelled` | ✅ PASS |
| SYNC-05 resend, one row | one row per `external_id` | `tests/api_sync_test.go:109` - `second.Summary != {Received:1, Unchanged:1}`; `:116` - `countTrips != 1` | ✅ PASS |
| SYNC-06 concurrent same new id | one row, others `unchanged`/`updated` | `tests/repository_trips_test.go:205` - `n != 1 \|\| created != 1` (20 workers, others must be `unchanged` at `:196`) | ✅ PASS |
| SYNC-07 UTC storage | 20:00 CBA = 00:00Z next day | `tests/api_sync_test.go:125` - `!dep.Equal(2026-12-02T00:00Z) \|\| !arr.Equal(2026-12-02T14:00Z)`; `internal/domain/tz_test.go:28` | ✅ PASS |
| SYNC-08 newer cancelled releases pair | driver and vehicle NULL | `tests/repository_trips_test.go:141` - `driver != nil \|\| vehicle != nil` | ✅ PASS |
| SYNC-09 invalid items do not block, 200 | others stored, 200 | `tests/api_sync_test.go:140` - `status != 200`; `:154` - `countTrips != 2` | ✅ PASS |
| SYNC-10 item error shape | `failed`, `index`, `external_id`, `{field,message}` | `tests/api_sync_test.go:148` - `Outcome != "failed" \|\| Index != 1 \|\| ExternalID != "V20261201002"`; `:151` - `Errors[0].Field != "destination"` | ✅ PASS |
| SYNC-11 summary adds up | 6 counts, sum = received | `internal/service/sync_test.go:78` - `res.Summary != want`; `:82` - sum check | ✅ PASS |
| SYNC-12 envelope 400, nothing written | 400 + error body, 0 rows | `tests/api_sync_test.go:177` - `status != 400`; `:184` - `e.Error.Code != tc.code`; `:187` - `n != 0`; 1000 accepted at `:205` | ✅ PASS |
| SYNC-13 required fields | error on that field | `internal/domain/validate_test.go:65-73` table, assert `:121` - `errs[0].Field != tc.wantField` | ✅ PASS |
| SYNC-14 limits, 3 letters | error on that field | `internal/domain/validate_test.go:76-81`, assert `:121` | ✅ PASS |
| SYNC-15 unknown reference data | error on that field | `internal/domain/validate_test.go:84-86`, assert `:121`; HTTP `tests/api_sync_test.go:151` | ✅ PASS |
| SYNC-16 status enum | error on `status` | `internal/domain/validate_test.go:89`, assert `:121` | ✅ PASS |
| SYNC-17 naive local format | error on that field | `internal/domain/validate_test.go:92-96`, assert `:121` | ✅ PASS |
| SYNC-18 arrival after departure (instants) | error on `arrival` | `internal/domain/validate_test.go:99-103` (equal instant across zones), assert `:121` | ✅ PASS |
| SYNC-19 origin = destination | error on `destination` | `internal/domain/validate_test.go:106`, assert `:121` | ✅ PASS |
| SYNC-20 RFC 3339 `updated_at` | error on `updated_at` | `internal/domain/validate_test.go:109-110`, assert `:121` | ✅ PASS |

**Status**: ✅ All 20 ACs covered, asserted values match the spec.

---

## Discrimination Sensor

Isolated scratch: `git worktree add --detach <scratchpad>/wt HEAD`, removed with `git worktree remove --force`. Baseline `git status --porcelain` empty before and after (match).

| Mutation | File:line | Description | Killed? |
| -------- | --------- | ----------- | ------- |
| S1 | `internal/repository/trips.go:59` | `updated_at <` → `<=` (equal overwrites) | ✅ Killed (`TestRepoUpsertEqualIsUnchanged`, `TestAPISyncPDFPayloadTwice`) |
| S2 | `internal/repository/trips.go:84` | equal check disabled (equal reported `stale`) | ✅ Killed (`TestRepoUpsertEqualIsUnchanged`) |
| S3 | `internal/repository/trips.go:60` | `xmax = 0` → `xmax <> 0` (created/updated swapped) | ✅ Killed (`TestRepoUpsertCreates`, `TestAPISyncMixedBatch`) |
| S4 | `internal/repository/trips.go:59` | version guard removed (older overwrites) | ✅ Killed (`TestRepoUpsertOlderIsStale`) |
| S5 | `internal/repository/trips.go:57` | release on `scheduled` instead of `cancelled` | ✅ Killed (`TestRepoUpsertCancelReleasesAllocation`, `TestRepoUpsertScheduledKeepsAllocation`) |
| S6 | `internal/service/sync.go:116` | `stale` counted as `unchanged` | ✅ Killed (`TestSyncSummaryCountsAddUpToReceived`) |
| S7 | `internal/handler/sync.go:40` | `> 1000` → `>= 1000` | ✅ Killed (`TestAPISyncAcceptsThousandTrips`) |

**Sensor depth**: P0 (updated_at sync logic is high-risk): 7 manual mutations.
**Sensor result**: 7/7 killed.

---

## Code Quality

| Principle | Status |
| --------- | ------ |
| Minimum code | ✅ |
| Surgical changes | ✅ |
| No scope creep | ✅ |
| Matches patterns | ✅ |
| Spec-anchored outcome check | ✅ |
| Per-layer Coverage Expectation (domain 1:1, routes happy+edge+error) | ✅ |
| Every test maps to a spec requirement | ✅ (`TestRepoUpsertScheduledKeepsAllocation` maps to AD-004 edge case; `TestSyncRefDataErrorFailsCall` maps to design error table) |
| Documented guidelines followed: `CLAUDE.md`, `.specs/features/api/tasks.md` matrix | ✅ |

---

## Edge Cases

- [x] Midnight and zone crossing stored as UTC: `tests/api_sync_test.go:123-125`, `internal/domain/validate_test.go:43-47`.
- [x] Newer arrives first, older later is `stale`: `tests/repository_trips_test.go:99-117`.
- [x] Cancelled by sync, then older `scheduled` keeps it cancelled: `tests/repository_trips_test.go:115`.
- [~] Sync changes times of an allocated trip, applied without re-check: `tests/repository_trips_test.go:147` keeps the allocation, but the newer version uses the same times. The time-change path is not exercised. Low risk (same SQL statement).
- [x] Database error on one item is `failed` with `internal error`: `internal/service/sync_test.go:139`.

---

## Gate Check

- **Gate command**: `go build ./... && go vet ./... && go test -race ./...` with `TEST_DATABASE_URL=postgres://trip:trip@localhost:5432/trip_schedule?sslmode=disable` (Postgres 15 from `docker compose`, healthy).
- **Result**: 190 passed, 0 failed, 0 skipped (count includes subtests; whole repo).
- **Test count before feature**: 0 (greenfield).
- **Test count after feature**: 190 (repo-wide).
- **Skipped tests**: none. Warning: without `TEST_DATABASE_URL` every `tests/` test calls `t.Skip` (`tests/helpers_test.go:21-23`), so the gate can pass green with no integration coverage.

---

## Requirement Traceability Update

| Requirement | Previous Status | New Status |
| ----------- | --------------- | ---------- |
| SYNC-01 to SYNC-20 | Design / Pending (table not updated during Execute) | ✅ Verified |

---

## Summary

**Overall**: ✅ Ready

**Spec-anchored check**: 20/20 ACs matched spec outcome.
**Sensor**: 7/7 mutations killed.
**Gate**: 190 passed.

**What works**: idempotent upsert with strict-newer rule, created/updated/unchanged/stale outcomes, partial failure, envelope 400, full field validation, UTC storage.

**Issues found**: spec traceability table still says `Pending`; time-change-on-allocated-trip edge case has no direct test.

**Next steps**: update `spec.md` traceability to Verified.
