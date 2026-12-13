---
status: complete
date: 2026-10-04
last_reviewed: 2026-10-04
related_specs: [SPEC-007, SPEC-006, SPEC-003]
constitution_references: [I.1, I.2, II.2, II.14, III.2, III.3, V.2, V.3]
related_plans: [../../autonomy/autonomy-roadmap.md, agenda-reminders-and-followups.md, ../../autonomy/attention-policy.md, ../../autonomy/standing-goals.md, ../../cross-cutting/connector-auto-reply.md, ../../unattended-run-safety-hardening.md]
---

# Event-Driven Automation Triggers (file-drop, watch-for-change, run chaining)

**Status:** proposed — needs the decisions in [§ Decisions for the user](#decisions-for-the-user) before
Phase 2. Phase 0 changes no behaviour and can start immediately.

**Part of the autonomy program** (`../../autonomy/autonomy-roadmap.md`, moved here from `docs/PLANS/automation/` on
2026-10-04). Division of labour: the **agenda** (`agenda-reminders-and-followups.md`) owns *time*-based
starts; this plan owns *event*-based starts. Both start runs through the same dispatcher and run lane and
share one `RunReason` type (introduced by the agenda plan's Phase 1). Independent of the other milestones
— it can be built in parallel.

## Why this plan exists

Automations can only start on a clock or by hand. `models/workspace.go:8-10` defines exactly three
trigger types (`cron`, `interval`, `manual`). Most useful automation reacts to *something happening*:
a file arrives, a page changes, a previous job finishes. Today a user who wants that has to poll with a
short `interval` trigger and make the agent itself decide "is there anything to do?" — which spends a
full LLM run (and on a local model, the only GPU slot) just to find out the answer is "no".

| User benefit | Service benefit |
|---|---|
| **Drop a file, get a result** — put a PDF/CSV/log into `inbox/`, the automation processes it. No UI, no API call. | No wasted model runs on empty polls; the local lane (`local_concurrency` 1) stays free for real work. |
| **"Tell me when this changes"** — watch a URL or command output; the agent runs only when the content actually changed. | The change check is a cheap fetch + hash, not an LLM call. |
| **Pipelines without a mega task file** — automation B runs when A completes (or fails). Each step stays small, testable, and can use a different model. | Smaller task files fit small local context windows (see `../../memory/small-context-memory.md`); failures are isolated to one step. |

## Ground truth (verified in code, 2026-10-04)

| Fact | Source |
|---|---|
| `Trigger` interface is clock-shaped: `ShouldRun(lastRun, now)`, `NextRun(now)`, `Type()`, `Value()` | `backend/internal/core/automation/trigger.go:11-16` |
| Factory `automation.New` switches on the three types; unknown → error | `trigger.go:19-30` |
| Scheduling converts every trigger to a cron spec (`triggerToCron`) and registers it on `robfig/cron`; `manual` removes the job; any other type makes `scheduleAutomation` fail | `backend/internal/core/automation/scheduling.go:184-241` |
| Every fire goes through `admitRun` → run lane. The lane **dedupes by key**: a fire while the automation runs becomes its single pending rerun; a fire while queued is absorbed | `backend/internal/core/automation/admission.go:44-77` |
| `Dispatcher.Trigger(ws, name, recordingRef)` is the public manual entry point (also planned for connector `/run`) | `admission.go:30-36`; `docs/PLANS/cross-cutting/connector-auto-reply.md` |
| The dispatcher already owns an `fsnotify` watcher, but only on the **metadata** root (config hot-reload), not workspace files | `scheduling.go:244-258` |
| Run outcome is finalised in two places: `failRun` and `succeedRun`, both append to the global ledger via `RecordActivity` | `backend/internal/core/automation/execution.go:225-278` |
| `ExecuteRequest` carries `TaskContent` (the task file text); there is no field for "why this run fired" | `execution.go:397-414` |
| Outbound fetch with guardrails exists outside the agent: `NetworkTools.FetchURL(ctx, url)` | `backend/internal/core/tools/network.go:107` |
| Automation validation lives in `validateAutomation` and does not inspect the trigger (the factory does at register time) | `backend/internal/transport/http/handlers/dispatcher_handlers.go:85-112` |

## Design

### Two families of trigger

The clock-shaped `Trigger` interface stays as is. Event triggers are a **separate interface** so the
cron path is untouched:

```go
// EventSource starts watching and calls fire(reason) when its condition is met.
// It must return when ctx is cancelled (Constitution II.2/II.14).
type EventSource interface {
    Type() models.TriggerType
    Start(ctx context.Context, fire func(RunReason)) error
}
```

`scheduleAutomation` branches: clock triggers → cron job (unchanged); event triggers → a supervisor
goroutine per automation, tethered to the dispatcher's root context and cancelled on
unregister/update/workspace delete (the same lifecycle points that call `removeJob` today).

### The three new types

| Type | `value` | Fires when | Notes |
|---|---|---|---|
| `file` | path glob relative to the workspace, e.g. `inbox/*.pdf` | a matching file is created or finished writing (debounced: size stable for N ms) | Path resolved with `IsSecurePath` against the workspace root (Constitution III.3). Dotfiles and `.sandbox` ignored. |
| `watch` | `url:<https://…>` or `cmd:<command>`, plus `every` (min 5m) | the fetched body / command output **hash** differs from the last stored hash | URL via `NetworkTools.FetchURL` only (I.1, I.2) and the automation's `network_grant`. `cmd:` runs through the sandboxed shell (II.3) with the automation's allow-list. First check stores a baseline and does not fire. |
| `after` | `<automation-name>[:completed|failed|any]` | the named automation in the **same workspace** finishes with that outcome | Hooked in `succeedRun`/`failRun`. Cycle detection at register time (A→B→A refused). |

### Telling the agent why it was started

Reuse the shared `RunReason` (kind, a short human summary, source ID, and a bounded list of items),
defined by `agenda-reminders-and-followups.md` Phase 1. Event triggers fill it with kind `file` /
`watch` / `after` and items — file paths, a unified diff truncated Head/Mid/Tail per Constitution II.9,
or the upstream run's ID/status/output summary. It is passed through `admitRun` → `newExecuteRequest`
and rendered into the run's first user message by the single template in
`core/assistant/prompts/templates.go` (II.13 — no prompt strings elsewhere). If this plan is built
before the agenda plan, its Phase 1 delivers the `RunReason` plumbing instead, exactly as specified
there — the type must not be built twice.

**Batching rule (because the lane dedupes):** two files dropped while a run is in progress collapse
into one rerun. So `file` triggers keep a per-automation pending set; the rerun receives **all**
pending items, not just the last one. No event is lost; the run gets a list.

### Persistence

Per-automation trigger state (`watch` baseline hash, `file` items already processed) lives in the
workspace `state.json` next to `LastRuns`, written atomically (III.2). Processed-file tracking uses
path + size + mtime so a restart does not reprocess the inbox.

## Decisions for the user

| # | Decision | Recommendation |
|---|---|---|
| D1 | After a `file` run, what happens to the input file? (a) leave it, (b) move to `inbox/done/`, (c) agent decides | (b) — predictable and visible; failed items go to `inbox/failed/` |
| D2 | Minimum `watch` interval | 5 minutes (protects cloud quotas and remote sites) |
| D3 | May `after` chain across workspaces? | No for v1 — same workspace only (keeps the workspace jail and lock simple) |
| D4 | Max chain depth for `after` | 5 |

## Phases

### Phase 0 — Characterise (no behaviour change)
- Add tests pinning today's behaviour: unknown trigger type refused by `automation.New`;
  `scheduleAutomation` with a non-clock type errors; lane dedupe collapses two fires into one rerun.
- **Acceptance:** `cd backend && go test ./internal/core/automation/ -count=1` green with the new tests.

### Phase 1 — Event-source plumbing + `after` (smallest real trigger)
- `EventSource` interface, supervisor lifecycle in `scheduling.go`; `RunReason` through `admitRun`
  and `ExecuteRequest` (reused from the agenda plan, or built here per its spec if this lands first).
- `after` trigger hooked into `succeedRun`/`failRun`; cycle check in register.
- **Acceptance:** test — A completes → B admitted once with `RunReason{kind: after, source: A}`;
  A→B→A refused at register; unregistering B stops it firing. `go test -race ./internal/core/automation/`
  green (lifecycle code changed).

### Phase 2 — `file` trigger (needs D1)
- Watcher on the workspace directory (separate `fsnotify` instance from the metadata watcher),
  debounce, pending-set batching, processed tracking, D1 move semantics.
- **Acceptance:** tests — three files dropped during a run → exactly one rerun receiving all three;
  restart does not reprocess; a symlink escaping the workspace is ignored; `go test -race` green.

### Phase 3 — `watch` trigger (needs D2)
- URL fetch via `NetworkTools`, `cmd:` via sandboxed shell, hash baseline in state, diff summary.
- **Acceptance:** tests with an `httptest` server — unchanged body → no fire; changed body → one fire
  with a truncated diff; blocked domain → trigger reports an error state and never fires.

### Phase 4 — API, UI, docs
- `validateAutomation` validates the new types' values up front (400 with a clear message).
- Automation form (`frontend/src/composables/automation/useAutomationForm.ts` and the automation
  components under `frontend/src/components/AgentIde/automation/`) gets the three types with
  type-specific inputs; automation list shows "waiting for: inbox/*.pdf" instead of a next-run time.
- SPEC-007 §II.1 amended (new trigger types, batching rule; `RunReason` itself is specified in
  SPEC-011 — see `../../autonomy/autonomy-roadmap.md` R4); `docs/api-reference.md`.
- Any notice a trigger produces (e.g. a `watch` trigger's "changed" message) goes through the attention
  policy once `../../autonomy/attention-policy.md` Phase 2 lands.
- **Acceptance:** `npm test && npm run build`; `npm run test:visual` (UI change);
  `./scripts/check-agent-harness.sh` green.

## Risks and non-goals
- **Event storms** (a tool writing 1 000 files into `inbox/`) — bounded by debounce + batching + the
  lane's single pending rerun; the item list passed to the agent is capped.
- **Self-triggering** — an automation writing into its own watched folder. Mitigation: ignore files
  written by the same automation's run (tracked by run ID), and document it.
- **Non-goal:** generic inbound webhook triggers — owned by `../../cross-cutting/connector-auto-reply.md`.
- **Non-goal:** cross-workspace pipelines and DAG editors (D3).
- **Non-goal:** one-off or user/agent-scheduled *times* — owned by `agenda-reminders-and-followups.md`.
- **Reuse by goals:** `../../autonomy/standing-goals.md` may attach a `watch` source to a goal instead of polling; the
  `EventSource` interface must therefore not assume its owner is an automation (owner = automation or
  goal).

## Remaining Work
None. Built 2026-12-12 (SPEC-007 1.30, ADR-0139): `after` (Phase 1), `file` (Phase 2) and `watch` (Phase 3), validation and the form (Phase 4). The owner asked to finish the open
items, taken as yes to D1 to D4 as recommended. Two deliberate differences from the design above: files and pages are **looked at on a timer** (no second `fsnotify`
watcher), and a run is **handed no diff or item list** (the task reads them itself); both are in ADR-0139. Not measured: a live run on vertex with a real inbox and
a real page (owner check).
