---
status: active
date: 2026-12-09
last_reviewed: 2026-12-09
related_specs: [SPEC-003, SPEC-005]
related_plans: [service-review-fixes, backend-hot-paths-and-leak-hardening]
---

# Service review backlog: the items that need no owner decision

**Status:** active. These are the backlog items from the [2026-12-09 service review](../../audits/2026-12-09-service-review.md)
that the owner asked to have done without further decisions (2026-12-09: "do all the ones that don't need my decision").
Phases 1–7 merged in #405 (v0.197.0). The owner then decided the rest (2026-12-09: "bundle all", with S4 at 0700, a clean,
quiet, phone-first UI, and the remote-image toggle skipped): phases 8–12 below. Closing stale proposed plans (D1b second half) is
the owner's call per plan, so it is a list to answer, not a change.

## Scope

| Phase | Review id | Change | Test first |
|-------|-----------|--------|------------|
| 1 | M1 | **`validateFilePath` split into small predicates.** The path-traversal guard is read as a list of named checks, each with a table test. Behaviour and error text are unchanged. Then `proxy.doRequest` (done: `upstreamRetry`), after its two untested invariants were pinned. | Characterization table test of the current guard, written and green before the split |
| 2 | P2 | **`/v1` body read once.** Measured first: 27 ms and 21.6 MB per call for a 1.6 MB chat. The body is passed as bytes (`bodyModel`, `withModel`, `setSessionHeader`), a body that already names the provider's id is untouched, and the rewrite keeps the raw values (`composeObject`): 20 ms and 9.9 MB. | `BenchmarkInferenceBodySteps`, `TestWithModel` |
| 3 | U4 | **One Add a model, in the page head on every pane, starting from the provider on screen** (and its only key); the pane's header button removed; per-key buttons only with two keys or more. A first version only hid the head button on provider panes: that left two buttons there and made the head button come and go, so it was redone after the owner questioned it. | `Models.component.test.ts` (one button, stable on every pane, disabled with no key, per-key with two keys) |
| 4 | U5 | **Storage rows show a readable title**, the file name second. | Storage row test |
| 5 | U7 | **Skeleton while the first chat loads.** | e2e: `assistant.visual.spec.ts` holds `/state` back and expects the placeholder |
| 7 | S5b | **systemd watchdog instead of a public health route** (owner's choice, 2026-12-09). `platform/sdnotify` sends READY once the service answers, a ping every third of `WatchdogSec` while the database answers and `GET /admin/` is served in process, STOPPING at shutdown; `boot.startWatchdog` in `Serve`; the unit sets `Type=notify`, `NotifyAccess=main`, `WatchdogSec=60`. | `sdnotify_test.go`, `watchdog_test.go`; the real binary under a fake socket and under a systemd user unit, frozen with SIGSTOP: killed on `Watchdog timeout` and restarted |
| 6 | U6 | **Visual baselines for Dashboard, Assistant, Automations and Activity** (desktop and phone), added last so they are generated once. | The baselines themselves (`activity.visual.spec.ts` is new) |

### Phases 8–12 (owner-decided, 2026-12-09)

| Phase | Review id | Change | Test first |
|-------|-----------|--------|------------|
| 8 | S4 | **Run folders are the service account's alone (0700) and the report and meta are written atomically** (`storage.WriteAtomic`, `storage.MkdirAllClass`, class `ClassUserContent`: files stay 0644). Existing folders keep 0755 until the 30-day reaper removes them; nothing is migrated. | `TestRunDirOwnerOnly`, `TestRunFilesWrittenWhole` (red first: 755) |
| 9 | P3 | **Measured, not built: mermaid stays at 11.** First flowchart: 11 fetches 197 KB gzip, 12 fetches 658 KB, tiny is one 837 KB file (learnings/admin-ui.md). | The measurement harness (Vite build + Chromium, bytes fetched before the first diagram) |
| 10 | feature 2 | **Backup and restore** (ADR-0130): `platform/backup` (`Write`, `Stage`, `ApplyPending`), policy in `app/backup.go`, routes `POST /admin/api/system/backup`, `GET/POST/DELETE /admin/api/system/restore` (POSTs step-up), apply at start in `boot.Startup`, Storage row for the restore folders, the Backup card in Settings · Storage, Constitution I.4 list amended. | `backup` package tests (WAL snapshot, refusals, round trip, undo), handler and policy tests, `useBackup`, `BackupCard`, `postForFile`, visual `settings-backup`; a round trip on a copy of a real data folder |
| 11 | U2 | **Settings on a phone and one quiet save model**: `/settings` is a list of sections on a phone (`SettingsMenu`), each section its own page with a way back; `SettingsActions` shows only with something to save and sticks above the bottom tabs; the log level is saved with the rest (`saveLogLevel`); restart moved to `useRestartBackend` (Settings and a restore share it). | `Settings.component.test.ts` (phone list, back link, edit kept, log level saved and discarded), the updated save-row tests, visual `settings-menu` and the save-bar check |
| 12 | D1b | **Nine merged handoffs harvested and deleted**: their open items moved to `scene-topics-on-demand`, `sources-and-panels`, `agenda-reminders-and-followups` and README → Follow-ups left by archived plans. | `./scripts/check-agent-harness.sh` |

## Remaining Work

- [x] Phases 1–7 merged in #405 (v0.197.0).
- [x] Phases 8–12 built on `main`'s working tree, uncommitted (git is the owner's). Checks: see the final report of 2026-12-09.
- [ ] Owner: review, then branch, commit and PR. ADR-0130 and the Constitution I.4 line are `proposed` until that merge.
- [ ] Owner, after deploy on vertex: download a backup (asks for the passphrase), restore it once on the same machine, and check the
  log line "restore: the backup is in place" and that keys and sign-in are unchanged. Delete `.restore-previous/` from Storage when happy.
- [ ] Owner, after the #405 deploy on vertex: re-run the installer (or copy `docs/services/llm-proxy.service` and `sudo systemctl daemon-reload`), restart, and check `systemctl show llm-proxy -p WatchdogUSec -p Type` reads `60s` / `notify` and the service is `active (running)`.
- [ ] Owner decision: which of the proposed plans from October to close (the list is in the final report of 2026-12-09).
- [ ] Not done: the remote-image setting (skipped by the owner); a public health route (S5b was answered with the watchdog).
