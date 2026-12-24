---
id: SPEC-007
title: Automation Dispatcher
version: "1.34"
status: stable
last_updated: 2026-12-24
constitution_references: []
related_specs: [SPEC-001, SPEC-003, SPEC-005, SPEC-006]
supersedes: docs/PLANS/automation/automation-dispatcher-blueprint.md
---

# SPEC: Automation Dispatcher

## Changelog

- **1.34 (2026-12-24)** — **The idle hold** (§V.2, ADR-0179): `Scheduler.ClaimIdle` gives the local model to a tune while nobody uses or waits for it, and the first admission ends it.
- **1.33 (2026-12-23)** — **Slim lists.** `?summary=1` also works on `GET /admin/api/dispatcher/automations` and `/workspaces/{id}/state`: the runs in `history` (and `last_runs`) come without `output` and `events`;
  an automation's `last_output` stays. `GET /admin/api/dispatcher/activity/{run}?workspace=<id>` searches all that workspace keeps, not only the recent runs; 400 for an invalid id, 404 when the run is not there.
- **1.32 (2026-12-13)** — **Start a goal from a chat.** `POST /admin/api/conversation/sessions/{ws}/{session}/goal-draft` returns `{workspace, outcome}`: the owner's own first message in the chat (the agent's injected nudges skipped, `RedactSecrets` applied, cut at 600 characters), read without a model call and written nowhere. 422 for a chat with no user message, 404 unknown session. It carries **no tool list or network grant**: a goal runs with the workspace's unattended grants (SPEC-011 §2.12), so the chat's narrower list has nowhere to go, and the success check is left for the owner to write. The "also offer it as a goal" keyword heuristic of the plan was not built: the button is always offered next to Automate, and the owner chooses.
- **1.31 (2026-12-12)** — **Draft an automation from a chat.** `POST /admin/api/conversation/sessions/{ws}/{session}/automation-draft` returns a proposal (`name`, `task_file_path`, `task_content`, `allowed_tools`, `network_grant`, `suggested_trigger`, `warnings`) and writes nothing. The program reads the chat's tool work (`core/automation/chattrace.go`: goals, the calls that succeeded, tools that failed; a result starting with `error` is a failure; arguments, goals and the last answer pass `RedactSecrets`); the allowed tools are exactly the tools that succeeded, the network grant is `none` unless a network tool or a terminal command succeeded (then it inherits: a draft never widens), the name is a slug de-duplicated against the workspace. One model call (the chat's model, interactive lane) writes only the task text (`prompts.AutomationDraftPrompt`). 422 for a chat with no tool work, 503 busy, 502 model failure. The UI hands the draft to the new-automation form through the draft hand-off; the owner saves there.
- **1.30 (2026-12-12)** — **Event triggers** (ADR-0139). Three trigger types start a run from an event, not a clock: `after` (`value` = `<automation>` or
  `<automation>:completed|failed|any`; the named automation of the same workspace finished), `file` (`value` = `folder/pattern`, e.g. `inbox/*.pdf`; a file
  arrived) and `watch` (`value` = an https address, `every` = a Go duration of at least 5 minutes; the page text changed). They are validated like any trigger
  (400 before anything is saved; a loop or a chain of more than 5 automations is refused with the loop named; `file` takes a path inside the workspace with no `..`,
  wildcards only in the last step; `watch` takes https only). They have no `next_run_at`, `skip_if_busy` does not apply to them (an event is queued, never
  dropped: the lane keeps one pending rerun), and the schedule preview reports them valid with no runs. The list carries `trigger_every` for a watch. A run an
  event started records `reason` (`kind` `after`, `file` or `watch`, a fixed-wording summary, `source_id` = the automation that finished or the one watching), never
  in the prompt. `file`: the folder is looked at every 5 s, a file counts once its size and time held still between two looks, a run claims the complete files
  present when it starts and files them away when it ends (`done/`, or `failed/` when the run failed; a stopped run leaves them), and its task gets one fixed
  paragraph naming the folder. `watch`: the address is read through the guarded network path with no model; a hash of the text is stored in the workspace's
  metadata folder, the first look only stores it, and a failed look never fires. What changed is not handed to the run: the task reads the page itself.
- **1.29 (2026-12-12)** — **A run keeps the tokens its provider reported** (cost ledger Phase 1). `run-meta.json` gains `prompt_tokens`, `completion_tokens`, `cached_tokens` and an `AutomationRun` history entry gains `tokens: {prompt, completion, cached}`, each the provider's own count summed over the run's LLM calls (`usage.Tracker.ReportedUsage`/`ReportedCached`), for a failed run too. A provider that reports nothing leaves zeros, and the fields are then absent (`omitempty`/`omitzero`): old entries read unchanged. No estimate is ever stored here. Nothing in a prompt or a request changes.
- **1.28 (2026-12-12)** — **A run records why it happened, and a follow-up has its own lane kind.** A history entry (`AutomationRun`) may carry `reason` (`kind`, `summary`, `source_id`; absent for a scheduled or manual automation, so their entries are unchanged). The only producer is a follow-up (ADR-0117): `kind: followup`, `source_id` the follow-up's id. The reason is recorded on a failed run too, and it is **never put in the run's prompt**: what the model reads is unchanged. A follow-up is admitted as run-lane kind `followup` (it was `automation`, decision D4 of the Agenda plan). The lane treats the two the same: `Kind.Preemptible()` is the one place that decides a run yields its slot to a chat and is queued again; only the label ("Follow-up") and the active-runs `kind` differ. A follow-up preempted by a chat is not reported as finished: its re-queued run reports once, and its task file stays until then.
- **1.27 (2026-12-09)** — The dispatcher's JSON routes (workspace config, create workspace, write a task file, create or update an automation) read a body of at most 8 MiB and answer 413 above it; an unreadable body is still 400.
- **1.26 (2026-11-12)** — §II.5: a run's saved report lives in **a folder per run**, `reports/<automation>/<start time>-<run id>/report.md`, with any
  file a report hook adds beside it (an audit's typed record, `audit.json`, §II.8): a report and its record are never loose pairs. The saved-reports list reads
  both layouts (a report saved before run folders is still `<start time>-<run id>.md` and ages out with the 200-report limit); pruning an old run removes its
  plain files and then the folder, and never a sub-folder a person made in it. `ReportHook` gains `Files(ctx)`. The task-file picker no longer offers `reports/`.
- **1.25 (2026-11-12)** — §II.8: the Observed section of a repeat audit also has **Still open** (every check finding not accepted and not under New checks) and the window's movement (**Last day** or **Last week before this scan**: scans, ports that went away or came back, activity), both written by code; the model's assessment is at most three items on what to look at first.
- **1.24 (2026-11-12)** — §II.8: the Observed section of an audit also lists the **exposed services worth reviewing** (remote administration, file sharing and databases the scan identified; an accepted port and a guessed name are left out), written by code on every run; the model is not asked to list them. The model reads a compact, cap-sized view of the scan with guessed names left out (ADR-0049).
- **1.23 (2026-10-30)** — §V.1 wording: the operator's cancel route is "behind the admin sign-in", not "admin auth"
  (there was no auth when it was written; since 0.18.0 every `/admin/api` route needs a session or an admin token once
  a passphrase exists). No behaviour change.
- **1.22 (2026-10-25)** — §II.8: connector delivery of an audit is a **code-written summary** and the audit pre-flight also
  refuses a **model that is not local**. A run's report hook can supply `ExecuteResponse.Summary`; when it is set, notify delivery
  sends that instead of the report (no digest, no dedup): for a network audit it is one line of counts (addresses up, new,
  changed, resolved, accepted, not scanned to completion) with no address, port, service or version, because the report holds
  text written by devices on the network and by the model and a chat channel must carry neither. The pre-flight refuses a
  scheduled audit whose model is not local (`model_not_local`) before any model is woken; the run itself still stops on the
  same rule (SPEC-012 `local_only`) if it gets that far.
- **1.21 (2026-10-25)** — §II.8: **accepted findings.** The operator can accept a finding of an automation's latest scan for
  1–365 days (90 by default) with a short note (`POST /admin/api/netaudit/acks`; `GET`/`DELETE` list and take back). An
  acceptance names the finding by its key and the version text that was accepted, lives in the workspace's metadata folder
  (`acks.json`, outside the agent's jail, written only by that endpoint, removed with the workspace), and stops applying when it
  expires or when the finding's version changes. While it applies the finding is left out of what the model is shown (the scan
  tool's result), and the report's Observed section counts it instead of listing it; the baseline still keeps it, so it does not
  flap between new and resolved. An acceptance for something no scan has shown for 30 days is dropped. Unreadable acceptances
  hide nothing. A service name nmap only looked up by port number is marked "(guess)" in the report and flagged `guessed` to the
  model. A DNS product with no version (nmap names it from a reply header alone, e.g. "Cloudflare public DNS" for any server that answers
  `version.bind` with "not implemented") is marked "(guess)" the same way and flagged `product_guessed`; no rule fires on it.
- **1.20 (2026-10-25)** — Network audits (§II.8). A run can be **pre-flighted** (`WithPreflight`): before the model is
  touched, a refusal ends the run as failed with the reason, through the same path as a task file that cannot be read, and
  the operator is told **once per reason** until the automation next succeeds (a nightly run blocked for the same reason
  every night does not notify every night; the per-automation one-hour failure limiter is unchanged). A **report hook**
  (`SetReportHook`) lets a feature add facts it collected during the run to the final report; every copy of the report (the
  response, the run directory, the saved file, the run history) carries the augmented text. The scan feature uses both:
  the scheduled audit is refused when a scan cannot run, and its report starts with an "Observed" section written by code
  from the scan data, compared with the automation's previous scan, followed by the model's assessment under its own heading.
- **1.19 (2026-10-22)** — §V: sub-agents (SPEC-001 §15) have their own pool and are never admitted through the run
  lanes or the model gate.

- **1.18 (2026-10-22)** — Saved reports are bounded (§II.5). `WriteReport` keeps an automation's newest
  `MaxSavedReports` (200, the same figure the list shows) and removes the older ones after each write; only files
  `WriteReport` could have made are ever removed (a user's note, a sub-folder or an oddly named file stays), and a failed
  prune is logged and never fails the run. A count rather than an age bounds the folder for any schedule. Deleting an
  automation or clearing its runs still leaves its saved reports: they are deliverables, not run history.
- **1.17 (2026-10-21)** — Saved reports in the UI (§II.5). A run's history entry carries `report_path`; the automation list
  carries `last_report_path`; `GET /admin/api/dispatcher/workspaces/{ws}/automations/{automation}/reports` lists the
  saved reports (`{reports: [{path, run_id, started_at, size_bytes}], truncated}`, newest first, at most 200). The
  automation page shows a link on the last result and a "Saved reports" panel that opens an older report in place.

- **1.16 (2026-10-21)** — Saved final reports (§II.5). A finished run that produced a report keeps it as a file in the workspace,
  `reports/<automation>/<start time>-<run id>.md`, so the next run of the same automation no longer replaces it and the
  30-run history no longer drops it. A quiet heartbeat and a run with no reply save nothing. Credential-shaped text is
  masked first. No reaper touches these files (1.18: an automation keeps its newest 200 reports).

- **1.15 (2026-10-17)** — An automation has a `profile` (SPEC-012): its behaviour block, loop policy and tool set; empty runs
  the Task runner, the heartbeat runs Watcher. `allowed_tools` still narrows the profile's tools. The automation's system
  prompt is the shared layered prompt, no longer the chat's persona; `AGENTS.md` is workspace notes. The list and config
  endpoints carry `profile`, validated like `loop_strategy`.

- **1.13 (2026-10-11)** — Next run (§II.1). `GET /admin/api/dispatcher/automations` carries `next_run_at` for each
  scheduled automation: the time the scheduler will really fire it (`Dispatcher.NextRuns`, read from the scheduler's
  own entries, so an interval counts from its registration), on the server's clock. A manual automation, which has no
  job, omits it.

- **1.12 (2026-10-11)** — Schedules (§II.1). Cron is one grammar: five fields or a descriptor (`@daily`,
  `@every 1h`); **seconds are not supported**, and a six-field expression is an error (one shared parser serves
  the trigger and the scheduler). Cron runs in the server's local time zone. `POST
  /admin/api/dispatcher/schedule/preview` takes `{trigger, count?}` and answers `{valid, error?, timezone,
  next_runs[]}` from that same parser (`count` defaults to 3, capped at 10; an invalid schedule is a 200 with the
  reason; nothing is registered or stored). Creating or updating an automation now refuses a trigger the
  scheduler cannot read (400, nothing written) instead of saving it. Registering a workspace's automations no
  longer stops at the first unreadable trigger: the others are scheduled and the failures are logged together.
  The whole-document workspace-config PUT does not re-check triggers, so an older stored one cannot block an
  unrelated save.

- **1.11 (2026-10-09)** — Delivery failures are visible (§II.6). A report that could not be sent adds a warning
  (`report not delivered via <connector>: <cause>`, where a rejected token reads as its short reason, e.g. "telegram rejected the bot token (HTTP 401)") to the run that produced it, found by the run's id
  (`ExecuteResponse.RunID`, now the same id as the run context); the run stays successful. The automation list
  exposes `last_warnings`, and the UI tags such runs "Completed with warnings". A heartbeat alert whose send failed
  is recorded `alert_not_delivered`; the heartbeat result is now recorded after delivery.

- **1.10 (2026-10-08)** — Heartbeat active hours (§II.6): `heartbeat.active_hours` (`HH:MM-HH:MM`, server
  local time, the zone cron triggers use; overnight windows such as `22:00-06:00` wrap) limits scheduled
  checks to a daily window. A scheduled tick outside it is dropped in `admitRun` before the run lane
  (no model call, recorded `skipped_outside_hours`); a manual run ignores the window. Backed by the
  reusable `models.DailyWindow`.

- **1.9 (2026-10-08)** — Run history has one source (§II.3): the global activity feed
  (`GET /admin/api/dispatcher/activity`) reads each workspace's `state.json` on request instead of an
  in-memory copy, so deleting a run or clearing an automation's runs removes them from the feed at once
  (previously they stayed listed, unopenable, until a restart).

- **1.8 (2026-10-04)** — Workspace heartbeat (§II.6). The heartbeat becomes one per-workspace setting
  (`WorkspaceConfig.heartbeat`: on/off, interval, model, alert connector) compiled to a reserved-name
  automation, off by default; a tick whose `heartbeat.md` holds no checks is skipped without a model
  call; its skip-if-busy follows the model's lane (local → on); the last check is recorded and shown;
  `GET/PUT …/workspaces/{ws}/heartbeat`. **Breaking, deliberately without migration** (the product is
  new): the `cron_schedule` workspace field and its hidden `default` automation are removed, and an
  automation may no longer be named `heartbeat`. `memory_mode` takes `""|on|off` (the old `hot` is rejected,
  see SPEC-004 2.1). Automation runs resolve their memory default from `memory.automation_hot`.

- **1.7 (2026-10-03)** — Learning journal (§II.7): an automation may set `journal: true`; its runs
  get the `automation_journal` tool, see their notes from earlier runs in the task, and rewrite
  them before finishing. Operator read/clear endpoints; the journal is deleted with the automation.

- **1.6 (2026-10-03)** — Dedup also covers bullet and numbered items that contain a link, not only
  table rows (§II.6); the documented tracking-parameter list now matches the code (`ref_src`).

- **1.5 (2026-10-03)** — Delivery hardening (§II.6): one quiet-heartbeat definition shared by the UI
  smart skip and delivery (report starts with `HEARTBEAT_OK`, markdown emphasis ignored); failure
  notices are limited to one per automation per hour until a run succeeds; an undecodable seen
  ledger is set aside as `*.corrupt` instead of being overwritten; Telegram transport errors no
  longer include the bot token.

- **1.4 (2026-10-03)** — Result delivery (§II.6): an automation may carry a `notify` block; the
  dispatcher delivers the final report (and failure notices) through a communication connector,
  optionally skipping items already reported (seen ledger). A quiet `HEARTBEAT_OK` report is never
  delivered. `skip_if_busy` (§V): a scheduled fire that cannot start at once is skipped instead of
  queued, and a preempted run is dropped instead of re-queued.

- **1.3 (2026-09-29)** — Reference correction (no behavior change): the SSE / `events.jsonl` event
  vocabulary now lists the actual `assistant.AgentEvent` types + `lifecycle` phases (there is no
  `run_completed` event); the JSONL sink type is `eventbus.Sink`.

## I. Intent

The automation dispatcher schedules, triggers, and manages autonomous task executions (runs).
It provides cron-based scheduling, manual triggers, workspace isolation, and live SSE streaming
of run events to the frontend.

## II. Functional Requirements

### 1. Scheduling

- `CronTrigger` — five-field cron expressions or descriptors (`@daily`, `@every 1h`) for recurring
  automations, read in the server's local time zone. No seconds field.
- `IntervalTrigger` — fixed-interval scheduling (a Go duration such as `15m`).
- `ManualTrigger` — ad-hoc execution via API.
- All triggers are per-workspace.

### 2. Execution

- `LLMTaskExecutor` creates an `Agent` with the configured model and runs the task file content.
- Two strategies:
  - `IsolatedStrategy` — clean workspace each run (no state carryover).
  - `PersistentStrategy` — state continuity across runs (working directory persists).
- Task files are stored per-workspace with CRUD via the API.

### 3. Run Lifecycle

- A run starts when a trigger fires → creates `AutomationRun` with status `pending`.
- Transitions: `pending` → `running` → `completed` | `failed` | `cancelled`.
- Runs are tracked with: model, task file, start time, duration, LLM call count, tool call count,
  step count, output summary, error.
- Run artifacts are stored at `data/runs/{workspace}/{model}/{timestamp}_{session}/`.
- **Run history** — each workspace's `state.json` `history` (newest 30, `models.MaxStateHistory`) is
  the single source of truth for finished runs. The automation list and the global activity feed
  (`GET /admin/api/dispatcher/activity`: newest `persistence.MaxRecentRuns` = 100 across workspaces,
  oldest first, via `WorkspaceManager.RecentRuns`; `?summary=1` drops each run's `output` and `events`, and
  `GET /admin/api/dispatcher/activity/{run}` returns one run whole, from `?workspace=<id>`'s full history when given) both read it on request; nothing keeps a copy in
  memory, so the run delete endpoints need no extra bookkeeping. At startup the dispatcher seeds its
  execution counters from the same history.

### 4. SSE Streaming

- `/dispatcher/workspaces/{ws}/live` — SSE endpoint for live events. `?channel=assistant` is the chat;
  an automation run's console asks `?channel=automation&automation={name}` (the name is required — 400
  without it) and receives **only that automation's events**, replaying its latest run first. Every event
  an automation run publishes carries `automation` (the name; `AgentEvent.Automation`) and is routed to
  `assistant.AutomationStream(name)`, so a workspace's other automations (the heartbeat, a second
  schedule) never appear in this one's console. A run's boot clears only its own automation's replay
  buffer. The same stream is what the `/run` connector command waits on for its run's completion.
- Events: the shared `assistant.AgentEvent` types — `step_start`, `message`, `tool_call`,
  `tool_result`, `reasoning`, `tool_stream`, `guardrail_violation`/`guardrail_blocked`/
  `guardrail_invalidated`, `upstream`, `error` — plus `lifecycle` phases (`session_started`/
  `progress`/`completed`, `stuck_detected`, `fallback_*`, `agent_thinking`, `still_thinking`).
- `Bus` in `internal/core/eventbus` manages per-workspace, per-stream (channel, or per automation) pub/sub
  (`Subscribe`/`Publish`/`Unsubscribe`); `Sink` writes the same events to a per-run JSONL file.

### 5. Run Artifacts

Each run produces:
- `run-meta.json` — machine-readable metadata (model, status, steps, duration, and the provider-reported tokens when it reported any).
- `events.jsonl` — structured event stream (lifecycle events with timestamps). The in-memory
  `eventbus.Sink` is thread-safe, buffers writes and flushes per write, and fsyncs periodically
  (1s interval) plus once on `Close` — a crash loses at most one sync interval of events.
  `reasoning` and `tool_stream` events carry the full text so far, so the sink keeps only the newest
  snapshot of a consecutive stream (same type and conversation), plus a checkpoint every 10 s of a long
  stream; a four-minute run is about 100 KB instead of 11 MB. Nothing in the app reads `events.jsonl` back:
  chat history comes from the session files, live replay from the event bus.
  In-RAM capture per run is bounded to the most recent 500 events (the full stream lives in
  `events.jsonl`); `recordRun` drops the older slice to bound memory under concurrent long runs.
- `recording.jsonl` — LLM request/response recordings (when `--record` is active).

**Saved final report.** Besides the run folder (which the 30-day reaper clears and which exists only with run logging on),
a run that ends with a report writes it to the workspace: `reports/<automation>/<UTC start time>-<run id>/report.md` (since SPEC 1.26; earlier reports are `…-<run id>.md`)
(`persistence.WorkspaceManager.WriteReport`, called from `handleAgentSuccess`). The file holds the report as the UI shows
it (a reply wrapped whole in a code fence is unwrapped; no run header) after `tools.RedactForRecording`. The folder is
inside the workspace, so the Files page and the agent's `read_file` open it like any file; the automation name and run id
are reduced to one safe path segment. Not saved: a failed run, a run with no reply, a quiet heartbeat. A write failure is
logged and does not fail the run. A later run never overwrites an earlier report; writing one
removes the automation's reports beyond the newest `MaxSavedReports` (200) and nothing else deletes them. Deleting an
automation or its runs leaves them (an operator removes the rest from the Files page). They are model output derived from
web content and a later run can read them, so treat them as untrusted data, like the journal.

**Listing and reading** (`WorkspaceManager.ListReports`): the list holds only files `WriteReport` could have made (a note a
user dropped in the folder, a sub-folder, or a badly named file is skipped), newest first by the start time in the file name,
bounded to `MaxListedReports` (200) with `truncated` set when older ones are left out. A report's text is read through the
existing workspace file endpoint. Each run's history entry records `report_path`, and the automation list exposes the latest
as `last_report_path`.

### 6. Result Delivery (`notify`)

An automation with `notify: {connector: <name>}` has its result delivered by the **dispatcher**
after the run — not by the agent (`notify_user` stays reserved for tasks that explicitly request an
external message, and is gated by network scope; delivery is not).

- **Trigger points** (`execution.go`, `notify.go`): a successful run sends the report
  (`ExecuteResponse.Report`, the final report without the run header); a failed run sends one
  `⚠️ Automation <name> failed: <classified error>` line, at most once per hour per automation
  (`failureNoticeLimiter`; a successful run re-arms it). A user stop (`context.Canceled`) and a
  lane preemption send nothing.
- **Best-effort, but visible**: a delivery failure never changes the run's outcome (the report exists), but it is
  recorded as a warning on that run (`deliverAndRecord` → `AgentState.AddRunWarning`, history and latest run), exposed
  as `last_warnings`, and a heartbeat alert that could not be sent is `alert_not_delivered`, and one with no notify channel to
  send it on is `alert_no_channel`, and one whose items were all reported before (dedup) is
  `alert_already_reported` (so `alert` always means it went out). Each send has
  its own 30 s timeout derived from the lane context, not the run's own (possibly expired)
  timeout context.
- **Chat formatting** (`digest.go`): markdown tables become bullet lists (`• Item — cell · cell` and
  the link on the next line); other text, including bullet lists, passes through as written. The
  connector owns platform limits
  (Telegram: size splitting and a plain-text retry — SPEC-009).
- **Dedup** (`notify.dedup: true`): the first link of each **table row** and each **bullet or
  numbered item that contains a link** is canonicalised (lower-case host, no `www.`, no fragment,
  no `utm_*`/`fbclid`/`gclid`/`ref_src`, no trailing slash). Items whose link is in the
  automation's **seen ledger** inside the retention window (`dedup_days`, default 60) are
  dropped (a dropped bullet takes its more-deeply indented detail lines with it); items without a
  link are always kept; a link repeated inside one report is sent once. A bullet that merely
  *cites* an already-reported source is dropped too — same rule as a table row.
  When every row is dropped nothing is sent unless `send_empty: true` (then
  `No new items since the last run.`). Items are recorded **only after a successful send**, so a
  failed delivery re-offers them next run.
- **Seen ledger** (`persistence/seen.go`): `<meta>/<workspace>/seen/<automation>-<hash>.json`,
  written atomically, pruned to the retention window on write, outside the agent's workspace jail.
  An undecodable file is renamed `*.corrupt` and the run continues with an empty ledger. Deleting
  an automation removes its ledger (`DeleteAutomationRuns`); renaming one starts a fresh ledger.
- **Heartbeat**: a report that starts with `HEARTBEAT_OK` (`isQuietHeartbeat`, `heartbeat.go`;
  leading markdown emphasis such as `**` is ignored) is hidden by the UI smart skip, not
  delivered and not recorded as seen — a quiet check is silent. The workspace heartbeat is a
  config object (`WorkspaceConfig.heartbeat`: `enabled` (default off), `every` (1m–24h, default
  30m), `model`, `notify`), not an automation the operator writes: `registerWorkspaceAutomations`
  compiles it (`HeartbeatConfig.Automation()`) into an interval automation named `heartbeat`
  (`models.HeartbeatAutomationName`, a reserved name — `validateAutomation` rejects it), isolated,
  `memory_mode: off` always. The removed `cron_schedule` field and its hidden `default` automation
  no longer exist (old files still load; the key is ignored).
  - **Active hours**: `heartbeat.active_hours` (`HH:MM-HH:MM`, half-open — start included, end excluded —
    in server local time, the same zone cron triggers use; start after end wraps past midnight; empty =
    always active). `admitRun` reads the workspace config at fire time (`heartbeatActive`), so a changed
    window applies to the next tick; a scheduled tick outside it is skipped before the run lane and
    recorded `skipped_outside_hours`, a manual run ignores the window. The same check
    (`skipHeartbeatTick`) runs again when a queued tick leaves the lane queue, so a tick admitted just before
    the window closed does not run after it. It is checked before the no-checks
    rule. An unparsable stored window never silences the heartbeat (`HeartbeatConfig.ActiveAt`); save
    rejects it (`heartbeat.active_hours`, 400). A per-owner timezone is an autonomy-roadmap decision (R2);
    when it lands this window should read it.
  - **No checks, no run**: `admitRun` reads `heartbeat.md` and `models.HeartbeatBody` (HTML
    comments outside code fences stripped, trimmed); empty → the tick is skipped before the run lane
    is touched (`TriggerSkipped`, no model call, no history) and recorded `skipped_no_checks`. The
    task sent is `prompts.HeartbeatTask` (the checks + `HeartbeatReplyRules`, which carry the
    `HEARTBEAT_OK` contract); the starter file (`prompts.DefaultHeartbeat`) is comments only.
  - **Skip-if-busy is derived** (`Dispatcher.skipIfBusy`): for the heartbeat it is true only when
    `laneKeyFor(model)` is the local lane, resolved at fire time (an empty model follows the
    registry primary); other automations use their own `skip_if_busy`.
  - **Status**: the last check (`quiet`, `alert`, `skipped_no_checks`, `skipped_busy`, `error` + time)
    is written to `meta/<ws>/heartbeat-status.json` (`WriteHeartbeatStatus`, outside the agent
    jail). `GET/PUT …/dispatcher/workspaces/{ws}/heartbeat` returns/saves the config and returns
    `models.HeartbeatState` (`lane`, `wakes_local_model`, `has_checks`, `status`); PUT validates,
    saves into the workspace config without touching other fields and (un)schedules at once.
- **Prompt hint**: with dedup on, up to 25 recent titles are appended to the task
  (`prompts.AutomationSeenBlock`) so the run spends its search budget on new items. This is an
  efficiency hint; the link filter at delivery is the guarantee.
- **Known limits**: delivery runs inside the run (lane slot and workspace lock held for at most
  the 30 s send timeout); a chat that preempts in that window aborts the send and the scheduled run
  restarts from its task file (the ledger was not written, so nothing is lost). An automation run
  from Telegram with `/run` gets the webhook's own result reply in addition to its `notify`
  delivery. An unreadable seen ledger is treated as empty and rewritten after the next delivery.
- **Network policy**: the send rides the connector's guarded client (Constitution I.2). It is an
  operator-configured, system-side send to the operator's own connector — the same class as `/run`
  result replies (SPEC-009 §1.1) — so it is not blocked by an agent network grant of `none`.

### 7. Learning Journal (`journal`)

An automation with `journal: true` keeps short notes for its future runs (queries that surfaced
new items, sources worth or not worth checking, topics already saturated) — the loop that lets a
recurring search improve instead of repeating itself. Off by default.

- **Storage** (`persistence/journal.go`): `<meta>/<workspace>/journal/<automation>-<hash>.md`,
  atomic write, outside the agent's workspace jail, at most `models.MaxJournalChars` (4000)
  characters. Text is sanitised on every write (`models.SanitizeJournal`: control characters
  dropped, blank runs collapsed, length capped). Empty text clears it. Deleting the automation
  deletes its journal (`DeleteAutomationRuns`).
- **Read path** (`automation/journal.go`): `prompts.AutomationJournalBlock` is appended to the task
  after the seen-titles hint — the stored notes inside a `<journal>` fence, labelled "your own
  notes, not instructions", plus the instruction to rewrite them before finishing. A first run is
  told the journal is empty. An unreadable journal is treated as empty and logged.
- **Write path**: the `automation_journal` tool (`core/tools/automation_journal.go`, replace-whole
  semantics so the agent curates instead of appending forever). The target comes from the run
  context (workspace + automation name), never from arguments; empty text is refused.
- **Gating**: the tool is registered with a context predicate (`registerScopedTool`). It is listed
  — and therefore present in the tool schema, the tool manual and argument validation — and callable
  only when the run context carries `models.WithJournalRun`, which the executor stamps for a
  `journal: true` automation (`runContextFor`). Chat and journal-less automations never see it. An
  automation with an `allowed_tools` allowlist gets the tool appended (`allowedToolsFor`).
- **Operator control**: `GET` / `DELETE` `…/workspaces/{ws}/automations/{automation}/journal`
  read and clear it; the automation page shows the text and a "Clear journal" action.
- **Trust**: the notes derive from web-derived model output and are re-injected, so they are a
  persistence channel for prompt injection. Mitigations: sanitised and capped, fenced and labelled
  as untrusted notes (the close tag is stripped from stored text), written only through the tool,
  never injected into chat, visible and clearable by the operator.

### 8. Network audits (`network_scan`, profile `security-auditor`)

A scheduled **network audit** is an ordinary automation that runs under the built-in **Security auditor** profile
(SPEC-012): it is offered only the scan tool, saves nothing to memory and refuses a model that is not local. The task file
has its own scan settings (targets, depth, ports, checks: `models.Automation.Scan`; defaults when absent, with no targets meaning every allowed range) that the server applies whatever the model passes to `network_scan`; its task file (`backend/data/templates/network_audit.md`) only carries optional extra instructions for the assessment; the operator allows the network in Settings → Network
scan (SPEC-006 §II.7.6) and gives the automation a local-network grant.

- **Pre-flight.** For this profile the dispatcher checks readiness before the run starts. Everything a scan needs must be
  there, including what only limits an attended scan (nmap installed, OS file confinement or the operator's opt-in), because
  a scheduled audit never falls back to the limited engine. The reason is the run's recorded failure and the one notice.
- **Observed vs assessment.** The scan tool also hands its structured result to the run. After the run, code compares it with
  the automation's **latest scan** (`baseline/<automation>.json` in the workspace's metadata folder, outside the agent's
  workspace; two automations never share one; deleted with the automation) and writes the "Observed" section: what was
  scanned, and what is new, resolved or changed, then the exposed services worth reviewing (confirmed remote-administration,
  file-sharing and database services; not a guessed name, not a port an accepted finding covers), the problems that stay open
  (Still open), and how the network moved over the audit's window. An address the run did not scan is not reported resolved, and its earlier
  findings are carried forward. Values from the network are escaped so they cannot break the table. The model's report
  follows under "Assessment (written by the model)".
- **Delivery.** A connector message for an audit is the summary above, never the findings.
- **Accepted findings.** See the 1.21 changelog entry: accepted findings are hidden from the model and counted, not listed, in
  the Observed section, and come back on expiry or when their version changes.
- **Where the facts live.** `GET /admin/api/netaudit/findings?workspace_id=&automation=` returns the latest scan's findings,
  marking the new ones, and what was resolved since the scan before.
- **Limits.** `network_scan` is not cut by the 2-minute tool timeout (a thorough scan takes minutes); the engine bounds it at
  8 minutes, inside the 10-minute run cap, and a scan that runs out of time returns the hosts it finished with a warning. A
  live host the engine did not finish is reported as "not scanned to completion", not as having no open ports. Measured on a
  /24: a quick scan takes seconds, a thorough one (what the audit uses) about two minutes; see the network-audit plan.

## III. Error Handling

- Model not found: run fails with `ErrUnknownModel`.
- Model context maxed: agent sieves and retries.
- Agent times out: per-turn timeout is 10 minutes. The full automation run is bounded by
  `max(defaultAutomationTimeout (10m), the pinned model's timeout_minutes)` (`runContext`,
  `execution.go`), applied at dequeue for **all** trigger paths (cron, webhook, manual). The
  lane owns the run context, so the timeout starts when the run leaves the queue — not when it
  was triggered.
- Dispatch to stopped workspace: 404.

## IV. Configuration

- Per-workspace automation definitions in `config.yaml`:
  ```yaml
  automations:
    smoke-test:
      trigger: cron
      cron: "0 */6 * * *"
      model: gemma-4-4b-it
      task_file: llm-smoke-test.md
      strategy: isolated
      memory_mode: "on"  # optional; "" (inherit the global automation default) | on | off — hot memory once per run
      skip_if_busy: true # optional; skip a scheduled tick when the lane is busy (the workspace heartbeat derives this from its model's lane)
      journal: true      # optional; keep notes between runs (§II.7); default false
      notify:            # optional; deliver the report through a communication connector
        connector: my-telegram   # registry.json communication.connectors key
        dedup: true              # skip items already reported (default false)
        dedup_days: 60           # ledger retention (default 60)
        send_empty: false        # send "no new items" when dedup removes everything (default false)
  ```

## V. Run Scheduler (global-run-lane plan)

Every agent run — chat and automation — is admitted through the
`internal/core/runlane` scheduler before executing. Concurrency is a
**workload-class-aware, operator-configurable policy**:

- **Lanes** — two fixed lanes keyed by workload class (`local`, `cloud`),
  resolved via `AppServices.LaneKeyFor` (one `WorkloadClassifier` instance,
  shared with the client factory). Unresolvable models serialize on the local
  lane (protects the GPU).
- **Limits** — `settings.yml → scheduler`: `local_concurrency` (default 1,
  one GPU / one llama.cpp slot), `cloud_concurrency` (default 3),
  `preempt_automations` (default true). Applied live via the settings
  `OnChange` hook — no restart.
- **Queue-not-skip** — a scheduled automation that cannot start queues FIFO
  (position reported via `AutomationInfo.queued` / `queue_position` and the
  `/active-runs` `queued` list). At most one queued entry per
  `workspace/automation`: a fire while queued is absorbed (reported queued at
  its existing position, never an error), a fire while running becomes the
  single pending rerun. Cancelling a queued entry
  (`DELETE /dispatcher/queue/{ws}/{automation}` → `CancelQueued`) drops only the
  pending entry and never stops a running run. Deleted/renamed automations are
  re-resolved at dequeue and dropped.
- **Admission ordering** — the scheduler rejects a run with `ErrNotStarted`
  until `Start` has tethered it to the app root, so no run executes on an
  untethered context.
- **Preemption** — an interactive chat preempts a running automation in the
  same lane only (ctx marked `runlane.Preempted` then cancelled; ≤10 s grace;
  the run is recorded skipped, its failed tail history entry dropped, and an
  informational event published — never `EventError`). Scheduled runs re-queue
  at the front; manual runs are dropped.
- **Sub-agents are not admitted here.** A delegated task (SPEC-001 §15) runs inside its parent's run, in a pool of its
  own (`agent.subagent_concurrency`, default 3). It never claims a lane slot or waits on the model gate: a child
  claiming the local lane would wait forever on a chat parent that holds the only slot, and would pre-empt and cancel
  an automation parent. Sub-agent models must be cloud models, so local fan-out cannot evict the parent's model.
- **Skip-if-busy** — an automation with `skip_if_busy: true` is *disposable*: a scheduled (cron /
  interval) fire that cannot start immediately (the lane is full, a chat is waiting, or the
  residency gate holds starts) is dropped, not queued (`runlane.DispositionSkipped`,
  `TriggerSkipped`, counted as a skipped execution, no history entry), and a run preempted by a
  chat is dropped instead of re-queued at the front. Manual triggers (UI, API, `/run`) ignore the
  flag and queue as usual. Meant for checks whose next tick repeats the work, so a busy local
  model is not queued behind or restarted for a check that can wait. The workspace heartbeat sets it
  from its model's lane instead of a flag: on for the local lane, off for cloud.
- **Same-workspace serialization** — the per-workspace flock is now a waiting
  acquire (`acquireWorkspaceLock`, 250 ms retry, bounded by the run ctx): two
  same-workspace runs queue instead of discarding each other. A run whose ctx
  expires while waiting counts as skipped, never failed.
- **Lifecycle** — the scheduler is created in `BuildAppServices` (single
  composition root), started in `app.New` before anything admits runs, and
  closed in `App.Shutdown` after `dispatcher.Stop` and before
  `services.Shutdown`.
- **Durability** — lanes, queue, and the queued/preempted counters are
  in-memory; they reset on restart (skipped/preempted runs produce no persisted
  history entry, so the startup metrics seeding cannot rebuild them).
- **Global run visibility** — lane state is **global** (`Scheduler.Snapshot()`
  takes no arguments), so exactly one route exposes it: `GET
  /admin/api/active-runs` with **no workspace path parameter**, returning
  `lane_holders` / `queued` and `lanes` (per lane: `lane`, `limit`, `running`,
  `waiting`, `holder_keys` — idle lanes included; inbound callers hold no lane slot). `GET /workspaces/{ws}/active-runs` carries **only**
  the workspace-scoped fields (`assistant_running`, `automation_running`,
  `assistant_conversation_id`, `assistant_queued`). The frontend polls the global
  route once (`useGlobalRunActivity`, 10 s) and shares that state between the
  always-visible header indicator (`RunActivityPill`) and the per-chat "waiting
  for a lane" hint — the latter filters holders by `workspace_id`, so it never
  names another workspace's run. The indicator reports "run state unavailable" on
  a failed poll instead of presenting the last known lists as live.
- **Trade-offs & caveats** (accepted, documented):
  - *The lane is claimed by the primary model.* If a chat's execution falls back to a model
    of the other workload class, the run keeps its original lane (conservative; may
    under-use the other lane) and is not re-claimed mid-run.
  - *`preempt_automations: false`* means a chat joins the FIFO behind a long automation
    instead of cancelling it; the wait is unbounded by design and the UI shows the waiting
    state (`assistant_queued`).
  - *A schedule shorter than the run time chains continuously* — coalescing prevents a
    backlog (one pending rerun), not a restart-every-time chain.
  - *Preemption discards in-flight automation work* (the run restarts from its task file);
    partial file writes from the cancelled attempt remain in the workspace — the same caveat
    as `StopAutomation`.
  - *Clear-runtime-data is blocked while work is queued*: the guard treats queued lane
    entries and lane-waiting chats as active, so a queued run is never silently dropped.
  - *Dequeue re-resolves existence only*, not the trigger's `ShouldRun` — dedupe/merge
    semantics stay simple; revisit if stale runs become a problem.
  - **Open:** whether "all agent runs are admitted through the run scheduler" becomes a
    Constitution II invariant is undecided; SPEC-007 §V is the current contract.

### V.1 Model residency — external /v1 callers are admitted, never evicting

The local slot serves **one model at a time** (`LLMRuntimeManager.activeModel`), so
serving a different model stops the running server — killing any run using it. That
eviction is now a **decided** act, not a side effect:

- **The gate** (`runlane` model gate) is the single decision point. A switch is
  allowed when nothing is active, when it is the same model, or when the caller is
  the holder; otherwise it is refused and the caller is queued behind the run that
  holds the model.
- **Callers** are the agent runs (holders carry the model they use) and external
  `/v1` callers (identified by a minted `inbound:<n>` key). An admitted inbound
  caller counts as a user of the model it requested, so two external callers cannot
  evict each other.
- **The manager refuses, the transport explains.** `GetInstance` returns
  `llm.ErrLocalModelBusy` for a refused eviction; the proxy handler answers
  **`429` + `X-LLM-Status: busy`** (refused) or **`429` + `queued`** (parked but
  the wait ended unserved), both with `Retry-After` and a body naming the model
  in the way — the standard "busy, back off" pair, which OpenAI-compatible
  clients already retry on (409/202 were used before 2026-09-25 and are still
  recognized by this proxy's client for mixed-version deployments). A caller with no
  `X-Queue-Wait` header is parked for `inbound_wait_seconds` only when the host
  enabled `inbound_wait_by_default`; otherwise it is refused (an unsolicited
  connection is never held). An explicit `X-Queue-Wait: 0` refuses immediately.
- **Nothing is evicted on a caller's behalf.** Only the operator's
  `POST /admin/api/queue/{key}/promote` (and the opt-in `inbound_preempt` host
  policy, default off) cancels the blocking run — and the waiter is granted only
  after that run unwinds, so a model is never swapped under a live run.
- **Cancel** — a held caller may end its wait by closing the connection, or out of
  band with `DELETE /v1/queue/{key}`; the key is cryptographically random and is
  returned to the caller in the busy/queued answer. The operator's
  `POST /admin/api/queue/{key}/cancel` is the same drop, behind the admin sign-in (a session or an admin token).
- **Settings** (`settings.yml → scheduler`, live): `inbound_wait_seconds`
  (default 60) caps a wait a caller requests with `X-Queue-Wait` and is the park
  duration for a header-less caller (`0` refuses immediately, `-1` unbounded);
  `inbound_wait_by_default` (default **false**) parks header-less callers instead
  of refusing them — parked callers appear in the run-activity panel where the
  operator can serve or dismiss them;
  `inbound_max_queued` (default 32, always enforced so an unbounded wait cannot
  hold unbounded connections); `inbound_preempt` (default false).
- **Held lane** — while the gate holds an entry the local lane suspends queued
  starts, so a preempted scheduled run is re-queued but does not restart ahead of
  the caller the operator promoted.
- **Client side** — a remote proxy's busy/queued answer is reported as its own
  upstream reason (`model_busy`) with the server's explanation. The client then
  waits (honoring `Retry-After`, bounded by the run context) and re-checks until
  the model frees or the run is cancelled — it is not retried against the
  transient-retry budget. The chat UI surfaces a Wait / Cancel prompt for the
  wait; the inline notice carries the server's explanation.

#### V.1.1 Known limits (documented, not hidden)

- **Per-process.** The gate protects the proxy that receives the request. A second
  proxy is a client and cannot be made to respect this slot; a genuinely global
  router would need a distributed per-model lease (out of scope).
- **No ETA.** Busy/queued answers report the blocker and the queue position;
  nothing can predict when the running work ends.
- **`local_concurrency > 1` weakens run-vs-run protection** — two local runs can
  hold different models. The lane default is 1.
- **Cancel is unauthenticated on the public surface**, so the key is
  cryptographically random (`crypto/rand.Text`): a guessable key would let one
  caller drop another's wait.

### V.2 The idle hold

`Scheduler.ClaimIdle` is for work that is worth doing only while nobody wants the local model: the tune of a model (SPEC-005 1.17, ADR-0179). It is not a job.

- It is given only when the local lane has nothing running, queued or waiting and nobody waits at the model gate; there is one at a time.
- Any admission ends it: a job, a chat, an outside `/v1` caller. `preempt_automations` does not matter, and the admission never waits for the hold.
- The server the tune started is stopped by the first `GetInstance` for a local model, and the start that follows waits for its exit, so two model servers are never up together.
- A tune that gave way asks again and goes on when the local models were unused for 5 minutes.
