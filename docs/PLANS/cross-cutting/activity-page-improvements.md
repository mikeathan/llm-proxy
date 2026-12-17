---
status: partial
date: 2026-12-17
last_reviewed: 2026-12-17
related_specs: [SPEC-003, SPEC-007]
constitution_references: [V.2]
related_plans: []
evidence: Owner, 2026-12-17, "can we improve all the activity page ... check each tab and features exposed and identify any bugs, performance issues, improvements, new features as well as better ui/ux" — a read-only audit of /admin/activity (Runs, App log, Process log) against code and the live API.
---

# Activity page: audit follow-ups (Runs, App log, Process log)

**Status:** partial. Phase A (performance and bugs) is merged (#470). Branch `activity-page-logs-viewer` builds phase B in order; B1 is done, B2 to B5 and phases C, D are not started. The page
is `frontend/src/views/ActivityView.vue`; the run ledger is `GET /admin/api/dispatcher/activity`.

## Built (phase A, harvest into SPEC-003 when merged)

- Run list read with `?summary=1` (no `output`/`events`; was 334 KB per 10 s poll, 96% output); the drawer reads one run from
  `GET /admin/api/dispatcher/activity/{run}`. Documented in `docs/SPECS/automation-dispatcher.md`.
- Process log fetched only while its tab is open (`processLogsActive` in `useLogs`).
- Log tabs: client-side level filter (`filterLogLines`) and a separately labelled "Server log level" (it is the saved, server-wide level).
- Process tab shows the last model start error; clear-log dialog says the server file is emptied; "Completed with warnings" status filter.

## Remaining work (in order)

### B. Logs: make them a real viewer
**B1 is built** (uncommitted on `activity-page-logs-viewer`): `GET /admin/api/app-logs/tail?offset=N` returns `{logs, offset, reset}`; `readLogSince` (`process_handlers.go`) returns only complete lines after `offset`, resets on first read, truncation or a gap over 64 KB, and starts a reset read on a line boundary. `useLogs` sends its offset, appends, and caps the buffer at 512 KB. Harvest into the SPEC when merged.

| # | Item | Acceptance check |
|---|------|------------------|
| B1 ✔ | **Incremental app-log read.** `AdminAppLogsTailHandler` sends the last 64 KB whole every poll and the tail can start mid-line (`readTail` seeks to a byte offset). Return an offset/size and let the client fetch only new bytes; align the first line. | Poll body is only the new bytes when nothing rotated; first line is never partial; truncation (Clear) resets the client. |
| B2 | Faster refresh while focused (the 10 s `POLL_INTERVAL_MS` feels frozen for a live log), or an SSE tail. | New lines appear within ~2 s with the tab focused; no requests while hidden (`usePolling` rule). |
| B3 | Search box with match count and next/previous; wrap toggle; Pause/Follow with an "N new lines" jump button. | Component tests for each; scroll position is kept while paused. |
| B4 | Download button (the `/admin/api/app-logs` endpoint exists and has no UI). | Downloads the file; filename from the server header. |
| B5 | Colour lines by level (`[WARN]`/`[ERROR]`) without relying on colour alone; format the leading timestamp. | Level has a text marker as well as a colour. |

### C. Runs: find and act on problems
| # | Item | Acceptance check |
|---|------|------------------|
| C1 | Sortable columns (Finished, Duration, Automation, Status); the list is newest-first only. | Sort state in the route query (D18). |
| C2 | Run count and "updated Ns ago" plus a manual refresh; a "Failures only" chip beside the status select. | Count follows the filters. |
| C3 | Date-range filter (last hour / 24 h / 7 d). | In the query; linkable. |
| C4 | Summary strip: failure rate, average duration, slowest automation over the filtered runs. | Pure function with a unit test. |
| C5 | Group repeated failures ("same error ×5, last 2 days ago"); show the whole error, not 48 characters. | Grouping key is the normalised error text. |
| C6 | Select several runs and delete them from the list (today only inside the drawer). | Uses the existing delete endpoints; confirm dialog states the count. |
| C7 | **A real "Cancelled" outcome.** A cancelled run is recorded as Failed with the text "context canceled". Add a status field on `models.AutomationRun` (backend, persisted, migrated for old rows) rather than matching error text. | `runOutcome` returns `cancelled`; filter and tag follow. Needs a SPEC-007 change, so ask first. |
| C8 | Export (CSV/JSON) of the filtered list. | Summary rows only. |

### D. Cross-cutting UX
- Deep-linkable tab (`?view=app|process`); today the tab is a local `ref` and a refresh returns to Runs.
- A failure badge on the Activity nav item (failed runs in the last 24 h).
- Re-run from a failed run's row (needs a decision: re-triggers an automation, a side effect).
- App and Process logs side by side, or a "jump to the log at this run's time" link.
- Server side: `WorkspaceManager.RecentRuns` re-reads every workspace's `state.json` per request; measure before caching (Constitution: no speculative caching).

## Traps found
- `useLogs` is a module-level singleton; a flag read at the start of `poll()` is not picked up mid-flight, so a tab switch calls `refresh` (which returns early while a poll is in flight; the next tick catches up).
- The "Completed" status filter used to include runs with warnings; it now means no error and no warnings.
- Visual check of the new log header (extra select) on a phone was not done: run `npm run test:visual` and look at 390 px.

## Start here
`frontend/src/views/ActivityView.vue` for B2 to B5 (B2 changes `POLL_INTERVAL_MS` use in `frontend/src/composables/system/useLogs.ts`).
