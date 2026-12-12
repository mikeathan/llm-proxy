---
status: complete
date: 2026-10-04
last_reviewed: 2026-12-12
related_specs: [SPEC-007, SPEC-001, SPEC-009, SPEC-003]
constitution_references: [II.2, II.10, II.13, II.14, III.2, III.3, IV.1, IV.2, V.2, V.3]
related_plans: [../../autonomy/autonomy-roadmap.md, ../../autonomy/attention-policy.md, ../../autonomy/standing-goals.md, ../../autonomy/event-driven-triggers.md, ../../autonomy/autonomy-ux-design.md]
---

# Agenda — Reminders and Self-Scheduled Follow-ups (milestone M1)

**Status:** complete 2026-12-12 (closed out; what was left moved to the plans named under Remaining Work). The **reminder** half is built (2026-10-11): store, scheduler, `schedule_reminder` /
`list_reminders` / `cancel_reminder`, default channel + owner timezone settings, Overview list. Behaviour is specified in
[SPEC-011](../../../SPECS/reminders.md); the design and plan were
[`docs/PLANS/ARCHIVE/autonomy/reminders-design.md`](reminders-design.md) and
[`docs/PLANS/ARCHIVE/autonomy/reminders-implementation.md`](reminders-implementation.md). Reminders were built
**without** `RunReason`, the run-lane `agenda` kind, snooze or the Agenda/Today view, and use their own table
(`core/reminders`), not `AgendaItem`: the follow-up work below must either extend that table with `action=run` or
migrate it. D2 (recurring reminders: yes) and D3 (late < 12 h, else missed) are implemented as recommended.

## Why this plan exists

The assistant has no sense of *future time*. It can't remind you of anything, and it can't decide "I'll
check this again tomorrow". Automations are the only scheduled thing; they are fixed tasks the
operator writes by hand and are the wrong shape for "remind me Friday at 9" or a one-off follow-up.

| User benefit | Service benefit |
|---|---|
| **Reminders** — "remind me Friday at 9 to call the bank", from the web chat or Telegram; delivered on time. No LLM involved, so they cost nothing and can't be garbled. | One scheduling primitive that goals, follow-ups and digests all build on — instead of each inventing its own timer. |
| **The assistant comes back by itself** — "the parcel isn't shipped yet; I'll check again tomorrow 10:00" — and it actually does. | Follow-ups are ordinary runs through the run lane: same admission, residency, guardrails, recording, run history. |
| One place to see and cancel everything that is scheduled (Today/Agenda views). | `RunReason` gives every proactive run a recorded cause — debuggable and explainable. |

## Ground truth (verified in code, 2026-10-04)

| Fact | Source |
|---|---|
| Trigger types: `cron`, `interval`, `manual` only; all are persisted per workspace in `config.yaml` as part of an automation | `backend/models/workspace.go:5-10`, `:62-66`, `:103-121` |
| The dispatcher schedules with `robfig/cron/v3`; every fire goes through `admitRun` → run lane (dedupes per key) | `backend/internal/core/automation/dispatcher.go:16`, `:92`; `backend/internal/core/automation/admission.go:44-77` |
| Run lane job kinds: `automation`, `interactive`, `inbound` | `backend/internal/core/runlane/types.go:19-25` |
| `ExecuteRequest` has no "why did this run start" field | `backend/internal/core/automation/execution.go:397-414` |
| Outbound messages: `CommunicationTools.NotifyAll(ctx, message, connectorType)` sends text to every (or one type of) connector | `backend/internal/core/tools/communication.go:92-114` |
| Agent-facing notify tool is `notify_user` (manifest) | `backend/internal/core/tools/manifests/communication.json` |
| Adding a tool / tool category has an ordered checklist | `docs/architecture.md` → File Change Checklist |
| The webhook path passes `Timezone: "UTC"` to the agent regardless of the user | `backend/internal/transport/http/handlers/webhook_handlers.go:181` |
| Prompt strings live only in `core/assistant/prompts/templates.go` | Constitution II.13 |

## Design

### Data model (SQLite, roadmap R3)
```go
type AgendaItem struct {
    ID         string
    Owner      string        // "user" | "agent" | "goal:<id>"
    Workspace  string        // required for action=run; optional for message
    When       Schedule      // {At time.Time} one-off, or {Cron string, Until *time.Time}
    Timezone   string        // owner tz at creation (roadmap R2)
    Action     string        // "message" | "run"
    Message    string        // action=message: text delivered verbatim
    Task       string        // action=run: instruction for the agent
    Context    string        // why it was created (session ID, goal ID, user text) — bounded
    Limits     RunLimits     // model, allowed_tools, network_grant, max_steps (action=run)
    Urgency    string        // "low" | "normal" | "urgent" (attention policy input)
    Status     string        // scheduled | done | cancelled | failed | missed
    NextFireAt time.Time
    CreatedBy  string        // "ui" | "chat:<session>" | "telegram" | "agent:<run>"
}
```

### `RunReason` (shared, introduced here)
`RunReason{Kind, Summary, SourceID, Items[]}` is passed through `admitRun` → `ExecuteRequest` and
rendered into the run's first user message by **one** template in `prompts/templates.go`. Event triggers
(`event-driven-triggers.md`) and goal ticks (`standing-goals.md`) reuse it. Stored in the run history so
the UI's "why" panel can show it.

### Scheduler
- An `agenda.Service` owns a single timer loop (tethered to the root context — II.2/II.14) that wakes at
  the earliest `NextFireAt`, not a polling tick. Loaded from the DB at startup.
- **Missed items** (server was off): reminders due < N hours ago are delivered with "(late)"; older ones
  become `missed` and appear on Today. Runs are never replayed in bulk after downtime (D3).
- `action: message` → attention policy → connector/UI. No LLM, no run lane.
- `action: run` → `RunReason{Kind: agenda}` → run lane as a new job kind `agenda` (or `automation` with a
  synthetic name — decided in Phase 1 against SPEC-007 §V) in the item's workspace, with its limits.

### Creating items
| From | How |
|---|---|
| Web UI | Agenda view form (`autonomy-ux-design.md`) and a REST API |
| Chat (web or Telegram) | Agent tools `schedule_reminder(when, message)` and `schedule_followup(when, task)`; the agent resolves "Friday at 9" with the owner timezone (roadmap R2). The tool result echoes the absolute time so mistakes are visible immediately |
| Goals | `standing-goals.md` creates its own `goal:<id>` items |

**Limits on the agent** (agent-created items only): max open follow-ups per workspace, minimum gap
between follow-ups, maximum horizon (e.g. 30 days), and a follow-up chain depth limit (a follow-up that
schedules a follow-up …). Exceeding a limit returns a tool error the agent must report.

### API
`GET/POST /admin/api/agenda`, `PATCH/DELETE /admin/api/agenda/{id}`, `POST /admin/api/agenda/{id}/snooze`.

## Decisions for the user

| # | Decision | Recommendation |
|---|---|---|
| D1 | May the agent create follow-ups without asking? | Yes within limits (max 10 open per workspace, min 15 min apart, ≤ 30 days ahead); each is shown on Today and announced in the reply |
| D2 | Recurring reminders in v1? | Yes (cron + "until"); recurring *runs* stay automations |
| D3 | Missed reminders after downtime | Deliver if < 12 h late, else mark `missed` and show on Today |
| D4 | New run-lane kind `agenda`? | Yes — keeps lane metrics and the active-runs UI honest |

## Phases

### Phase 0 — Characterise (no behaviour change)
- Tests pinning `admitRun` dedupe and `ExecuteRequest` construction (the seams this plan touches).
- **Acceptance:** `go test ./internal/core/automation/ -count=1` green.

### Phase 1 — `RunReason` plumbing
- Type, propagation through `admitRun`/`ExecuteRequest`, prompt template, persisted on `AutomationRun`.
- **Acceptance:** a manual trigger with a reason → the first user message contains the rendered reason;
  history entry carries it; complexity check passes (`go run ./tools/check-complexity/`).

### Phase 2 — Store + scheduler + reminders (needs D2, D3)
- SQLite table, `agenda.Service` timer loop, missed-item policy, `action: message` delivery
  (directly via `NotifyAll` until `attention-policy.md` lands, then through it), REST API.
- **Acceptance:** fake-clock tests — fire at time, DST change, restart reload, missed handling; `go test
  -race ./internal/core/agenda/` (new package, new goroutine).

### Phase 3 — Agent tools + follow-ups (needs D1, D4)
- `schedule_reminder`, `schedule_followup` (manifest + tool + registry per the File Change Checklist),
  agent limits, `action: run` through the run lane with `RunReason{agenda}`.
- **Acceptance:** agent-loop test with a mock LLM calling the tool → item stored with resolved absolute
  time; limit exceeded → tool error; fired follow-up runs in the right workspace with its limits.

### Phase 4 — UI (after `autonomy-ux-design.md` Phase 2)
- Agenda view, Today "Next up" section, create/edit/snooze/cancel.
- **Acceptance:** `npm test && npm run build && npm run test:visual`.

### Phase 5 — Docs
- SPEC-011 (agenda + RunReason), SPEC-007 (new lane kind), `docs/api-reference.md`, tool manifest docs.
- **Acceptance:** `./scripts/check-agent-harness.sh` green.

## Risks and non-goals
- **Wrong times** (timezone, "next Friday" ambiguity) — absolute time always echoed back; the owner
  timezone is explicit (R2); tests across DST.
- **Agent scheduling spam** — limits above, plus the attention policy on delivery.
- **Non-goal:** calendar sync (a future MCP preset), location-based reminders.

## Remaining Work
**Closed 2026-12-12; the owner signed off the information architecture as built** (`/reminders` is the Agenda, no Today page, no calendar strip; ADR-0089, ADR-0064). Nothing is left to build in this plan. What was open moved to its owner: `/mute` and `/snooze` commands and the held-list dashboard card to `attention-policy.md` (they need `cross-channel-conversations-and-remote-approvals.md` Phase 1); a `RunReason` rendered into a prompt, only when a second producer (goal tick, event trigger) needs it, to `standing-goals.md` / `event-driven-triggers.md`. ADR-0113 to ADR-0115 are about sources, not reminders, and are tracked with the sources plans. **Live check on vertex, 2026-12-12 (owner's yes):** a follow-up made through the assistant (`fu-68b9370d841dc6f5`, `workspace-1`) was listed `open` with the right due time (the v0.183.2 15-minute edge holds: an earlier try for less was refused), fired at its time, and ended `failed` with "The run did not finish." The cause is not readable: `followup.Service.finish` keeps no error text (`backend/internal/core/followup/service.go`, the `o.Err` branch) and the one-off left no journal or report. So the reminders card and the Why-it-ran view were **not** seen with a successful follow-up. Built the same day (not deployed): the error text is kept in the record's `Note`; after deploy, re-run the check and read the cause.

**Re-read against the code 2026-12-12:** snooze is built for both (SPEC-011 1.8 and 1.9, `stacks/reminders`, `core/followup`); recurring runs stay automations (D2) and a follow-up is one-off by design (ADR-0117), so "`action: run` beyond a one-off" is not wanted. Built 2026-12-12 (SPEC-007 1.28): the run-lane kind `followup` (D4) and a recorded `RunReason` (history only, never prompted). Attention-policy routing was built the same day (ADR-0137, off by default). Built 2026-12-12 (the UI slice): no new Agenda page, since `/reminders` already is one (ADR-0089; autonomy-ux-design Phase 0); the `reminders` dashboard card now lists waiting and running follow-ups with the reminders (`utils/reminders/agenda.ts`, read-only per ADR-0064), and the run details show **Why it ran** from the recorded `RunReason`. The calendar strip is not built. Open then (closed above on 2026-12-12: the owner signed off the information architecture), and a `RunReason` rendered into a prompt only when a second producer (goal tick, event trigger) needs it.

Delivered: reminders (Phase 2 for `action: message`, the reminder tools of Phase 3), and one-off follow-ups: ADR-0117's core
`followup` service, the `schedule_followup` tool and the Follow-ups section of the Reminders page (#379, v0.175.0; the 15-minute
edge fixed in v0.183.2). (That list was overtaken: `RunReason`, snooze, the lane kind and attention routing were built later; see the first paragraph above.) Owed on vertex (from the
follow-ups handoff, harvested 2026-12-09): one "check again in 15 minutes" request must be listed `open` after v0.183.2; the
vertex workspace id is `workspace-1` (a test chat sent to `1` failed when due), and the `fu-test*` chats were deleted (none found on 2026-12-12; the `ctl-*`, `live-check-*` and `idxcheck*` chats were deleted with the owner's yes).
ADR-0113 to 0115 are sources decisions (still `proposed`), not part of this plan.
