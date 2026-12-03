# LESSONS - auto-maintained by scripts/lessons.py

> Machine-owned. Do NOT hand-edit. Changes are overwritten on the next `lessons.py` write.
> Canonical state lives in `.specs/lessons.json`. Edit lessons only via the script.
> promote_threshold=2 distinct features · window_days=45 · quarantine_threshold=2

## Confirmed (load these at Specify/Design)

Corroborated across multiple features. Safe to apply as guidance.

_none_

## Candidates (under observation - do NOT load as guidance yet)

Seen once or not yet corroborated. Tracked, not trusted.

### L-001 - Seed distinct values for every aggregate counter so a swapped counter changes the asserted output
- signal: `surviving_mutant` · recurrence: 1 feature(s) · scope: `tests` · harmful: 0
- features: schedule-export
- evidence: internal/service/export.go:52-57 (mutant E2) (tests)
- last seen: 2026-12-03T09:46:17Z

### L-002 - Give each lock its own concurrency test where only that lock serializes the contenders
- signal: `ac_gap` · recurrence: 1 feature(s) · scope: `concurrency` · harmful: 0
- features: trip-allocation
- evidence: CONC-02 (no evidence); A4 at internal/repository/allocate.go:64 (concurrency)
- last seen: 2026-12-03T09:46:17Z

### L-003 - Assert the error body code and content type, not only the HTTP status, when the spec names the body
- signal: `ac_gap` · recurrence: 1 feature(s) · scope: `routes` · harmful: 0
- features: schedule-export
- evidence: EXPORTV-01/02 tests/api_export_test.go:174,184 (routes)
- last seen: 2026-12-03T09:46:17Z

### L-004 - Define the exact response body fields in the spec instead of writing returns the resource
- signal: `spec_precision_gap` · recurrence: 1 feature(s) · scope: `spec` · harmful: 0
- features: trip-allocation
- evidence: ALLOC-01 tests/api_allocate_test.go:117 (spec)
- last seen: 2026-12-03T09:46:17Z

### L-005 - Test a configurable threshold with a non-default value at the rule that enforces it, not only at the call that receives it
- signal: `surviving_mutant` · recurrence: 1 feature(s) · scope: `service` · harmful: 0
- features: trip-allocation
- evidence: M11 internal/service/allocate.go:85; ALLOC-12 (service)
- last seen: 2026-12-03T10:12:24Z

### L-006 - Cover the composition root with a test so a configured value cannot be dropped between the loader and the service
- signal: `surviving_mutant` · recurrence: 1 feature(s) · scope: `wiring` · harmful: 0
- features: trip-allocation
- evidence: M12 cmd/api/main.go:92; ALLOC-12 (wiring)
- last seen: 2026-12-03T10:12:24Z

### L-007 - Assert that unrelated concurrent operations complete while a contended row is held, not only that they eventually succeed
- signal: `surviving_mutant` · recurrence: 1 feature(s) · scope: `concurrency` · harmful: 0
- features: trip-allocation
- evidence: M15 internal/repository/allocate.go:64; CONC-04 (concurrency)
- last seen: 2026-12-03T10:12:24Z

### L-008 - Exercise every route through the production route table, not only through muxes built inside the tests
- signal: `surviving_mutant` · recurrence: 1 feature(s) · scope: `wiring` · harmful: 0
- features: trip-allocation
- evidence: M17 internal/app/app.go:23; CANCEL-01 (wiring) (wiring)
- last seen: 2026-12-03T10:29:39Z

### L-009 - Wait until the contended request is observably blocked before starting the unrelated ones, so a non-blocking concurrency test fails on every run
- signal: `surviving_mutant` · recurrence: 1 feature(s) · scope: `concurrency` · harmful: 0
- features: trip-allocation
- evidence: M15 internal/repository/allocate.go:51; tests/concurrency_test.go:305-311; CONC-04 (concurrency)
- last seen: 2026-12-03T10:44:58Z

### L-010 - Hold the last lock in the acquisition order when proving unrelated operations do not block, so a shared lock at any earlier point is caught
- signal: `surviving_mutant` · recurrence: 1 feature(s) · scope: `concurrency` · harmful: 0
- features: trip-allocation
- evidence: M15b, M15c internal/repository/allocate.go:72; tests/concurrency_test.go:301; CONC-04 (concurrency)
- last seen: 2026-12-03T11:07:34Z

## Quarantined (failed when applied - ignore)

A confirmed lesson that recurred alongside failure. Kept for the maintainer to review.

_none_
