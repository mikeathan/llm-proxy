---
id: ADR-0138
title: The usage ledger extends the model call counts instead of adding a SQLite store
status: accepted
date: 2026-12-12
subsystems: [orchestrator, autonomy]
supersedes:
superseded_by:
---

# ADR-0138: The usage ledger extends the model call counts instead of adding a SQLite store

## Context
`docs/PLANS/orchestrator/cost-and-savings-ledger.md` (proposed 2026-10-04) called for a SQLite table, an asynchronous writer, a retention cleaner and
`/admin/api/usage*` endpoints (Phase 2). ADR-0085 (2026-11-25) later added `platform/modelstats`: every model call, chat or not, is counted per day and per
model with the provider's reported tokens, by `usagecount.Client` in the one client factory, in one small file with bounded retention (14 days), flushed at
shutdown, and read by `/admin/api/model-stats`. The plan's ground truth was not updated. Found 2026-12-12 while starting Phase 2, before any store was written.

## Decision
We will extend `modelstats`, not add a second store. Each per-model row gains optional slices (`cached_tokens`, `auto_*`: calls, failures and tokens of unattended
runs, read from `models.IsUnattendedRun(ctx)` in `usagecount`). They are slices of the same row, so the per-model rows keep their shape, `MaxModelsPerDay` still
bounds a day, an older file loads unchanged, and the Host health card and System stats do not change. `Store.AutonomousToday()` and `Report.Autonomous` are the one
new read: the seam a spend cap or an alert would use. Per-automation cost is already readable from `AutomationRun.Tokens` (SPEC-007 1.29).

## Rejected
- **The plan's SQLite ledger table:** a second source of truth for the same calls, a new goroutine and a new failure mode, for a view `modelstats` already serves.
- **Re-keying rows by model and source:** would list a model twice on the existing card and make the daily bound count each model per source.

## Consequences
- Retention stays 14 days: enough for a daily cap, too short for a "this month" view. Whether to lengthen it (or add a monthly roll-up) is an owner decision for Phase 4.
- The spend cap still waits on Phase 4 (prices): tokens are not dollars, and attention D3 keeps the cap off until then.
- Inbound `/v1` traffic is still uncounted (Phase 3).
- "Autonomous" means the context carries the unattended-run marker (`models.IsUnattendedRun`). Delegated helper calls (`delegation/runner.go`) set it too, so a helper the owner asked for in a chat is counted as autonomous. A cap meant to exclude owner-started work must separate those first.
