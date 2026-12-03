# STATE

## Decisions

### AD-001
- **Decision**: Build the service with Go 1.22 `net/http` (method-aware `ServeMux`), `pgx/v5` with plain SQL, `golang-migrate` for migrations, layered handler → service → repository, run through `docker compose`.
- **Reason**: The challenge grades transaction and lock control; a thin stack keeps that visible. No framework to learn inside a 3h30 budget.
- **Trade-off**: More hand-written SQL and request plumbing than with an ORM or a router library.
- **Scope**: All features.
- **Date**: 2026-12-03
- **Status**: active

### AD-002
- **Decision**: Enforce allocation rules (driver/vehicle overlap, driver rest) inside one transaction that takes `SELECT ... FOR UPDATE` on the trip row, then the driver row, then the vehicle row, in that fixed order, before checking conflicts and writing.
- **Reason**: Two dispatchers allocating the same driver serialize on the driver row, so the check-then-write cannot race. A fixed lock order prevents deadlocks. Easy to test with concurrent goroutines.
- **Trade-off**: Application-level enforcement, not a database constraint. A bug that skips the lock bypasses the rule. An exclusion constraint (`btree_gist`) was rejected because the rest buffer and allocation replacement make it awkward.
- **Scope**: trip-allocation, trip-sync (sync also locks the trip row on update).
- **Date**: 2026-12-03
- **Status**: active

### AD-003
- **Decision**: Store `departure` and `arrival` as `timestamptz` (UTC instants). Convert the legacy local wall-clock string with the terminal's IANA zone on input, and convert back with the same zone on output. All comparisons (overlap, rest, ordering) use the UTC instants.
- **Reason**: Origin and destination zones differ (e.g. CBA is UTC-4, GYN is UTC-3). Comparing wall-clock times would give wrong overlaps and rest gaps.
- **Trade-off**: The "day" of a trip for schedule and export is computed from the origin zone at query time, so the query converts per row.
- **Scope**: trip-sync, trip-allocation, daily-schedule, schedule-export.
- **Date**: 2026-12-03
- **Status**: active

### AD-004
- **Decision**: The legacy system owns trip data. A sync item is applied only when `updated_at` is strictly newer than the stored `updated_at`; equal or older is ignored. A newer sync is applied even if it conflicts with an existing allocation, and `cancelled` from sync releases the allocation. Local `/cancel` does not change `updated_at`.
- **Reason**: Makes resend idempotent and out-of-order safe with one comparison, and keeps the two systems from diverging on trip data.
- **Trade-off**: An applied time change can leave an allocation that now violates overlap or rest. It is accepted and listed as a known limitation. A newer legacy `scheduled` can reactivate a locally cancelled trip.
- **Scope**: trip-sync, trip-allocation.
- **Date**: 2026-12-03
- **Status**: active

## Handoff

- **Feature**: all (`.specs/features/*`)
- **Phase / Task**: Specify confirmed by user. Design and Tasks drafted in .specs/features/api. Next: user approves tasks, then Execute T1.
- **Completed**: none
- **In-progress** (file:line): none
- **Next step**: Approve tasks.md, then execute T1 (compose + Postgres).
- **Blockers**: none
- **Uncommitted files**: all of `.specs/`, `CLAUDE.md`, `.gitignore`, `.claude/settings.json`
- **Branch**: main
