---
status: partial
date: 2026-10-04
last_reviewed: 2026-12-12
related_specs: [SPEC-009, SPEC-001, SPEC-005, SPEC-003]
constitution_references: [II.2, II.13, II.14, III.2, IV.1, IV.2, V.2, V.3]
related_plans: [autonomy-roadmap.md, ../ARCHIVE/autonomy/agenda-reminders-and-followups.md, cross-channel-conversations-and-remote-approvals.md, standing-goals.md, ../orchestrator/cost-and-savings-ledger.md]
---

# Attention Policy — Quiet Hours, Interruption Budget, Digest, Autonomy Spend Cap (milestone M2)

**Status:** partial — Phases 0 to 2 built 2026-12-12 and decided by the owner the same day (ADR-0137): D1 off until switched on (the plan's numbers are the defaults once on), D2 only the system and approvals may mark urgent, D4 failure notices go through as normal; D3 (spend cap) waits for the ledger plan. Routed: `notify_user`, automation failure notices, follow-up answers; reminders, reports and netaudit alerts are not.

## Why this plan exists

An always-on assistant fails in one of two ways: it is **silent** (you never learn what it did) or it is
**annoying** (it pings you at 23:40 about something trivial). Today every message the agent sends with
`notify_user` goes out immediately to every connector — there is no notion of time of day, importance,
or "you have had enough messages today". Before the agenda and goals start messaging on their own, a
single policy must decide *whether, when and where* a message reaches you.

| User benefit | Service benefit |
|---|---|
| **Quiet hours** — nothing non-urgent between, say, 22:00 and 07:30. | One gate for every proactive message: a single place to test, log and explain delivery decisions. |
| **Interruption budget** — at most N pings a day; everything else waits for the digest. | Messages are coalesced and deduplicated, so a looping automation cannot flood Telegram. |
| **Digest** — one morning (or evening) summary of what was held. Nothing is lost. | Every notice records its decision → the "why" panel can answer "why didn't I get this?". |
| **Autonomy spend cap** — autonomous work (agenda runs, goal ticks) stops for the day at your limit and tells you. | Bounds the worst case of unattended runs on paid keys. |

## Ground truth (verified in code, 2026-10-04)

| Fact | Source |
|---|---|
| All outbound connector messages go through `CommunicationTools.NotifyAll`, which sends immediately to all matching connectors | `backend/internal/core/tools/communication.go:92-114` |
| The agent's `notify_user` tool has only `connector` and `message` parameters — no urgency | `backend/internal/core/tools/manifests/communication.json` |
| Direct replies to an inbound Telegram message go through `replyToChat` → `conn.Send` (a *response*, not proactive) | `backend/internal/transport/http/handlers/webhook_handlers.go:210-220` |
| Connector `Send` is text-only (`Send(ctx, message string)`) | `backend/internal/core/tools/communication.go:15-18` |
| The web UI already has toasts, a notification dot and run notifications | `frontend/src/components/ui/Toast.vue`; `frontend/src/composables/assistant/useRunNotifications.ts` |
| Token usage is persisted for chat turns only; automations and `/v1` record none yet (the spend cap depends on the ledger plan) | `../orchestrator/cost-and-savings-ledger.md` → Ground truth |

## Design

### One entry point
```go
type Notice struct {
    Source   string   // "agenda:<id>" | "goal:<id>" | "automation:<ws>/<name>" | "agent:<run>" | "system"
    Urgency  string   // "low" | "normal" | "urgent"
    Topic    string   // coalescing key, e.g. "goal:flat-hunt"
    Title    string
    Body     string
    Actions  []Action // optional buttons (approve/deny/snooze) — rendered by interactive connectors
    Reason   RunReason
}
func (p *Policy) Submit(ctx context.Context, n Notice) Decision // deliver_now | hold_for_digest | drop_duplicate
```
- `notify_user` gains an optional `urgency` parameter and calls `Submit` instead of `NotifyAll`.
- Agenda reminders, goal updates, consolidation reports and automation failure notices call `Submit`.
- **Exempt:** direct replies to a message you just sent (you are clearly present) and the approval
  request flow's *timing* (approvals are always `urgent`, but still respect a hard "do not disturb").

### Rules (evaluated in order, all deterministic)
1. **Duplicate/coalesce:** same `Topic` within a window → merge into one pending notice ("3 updates on
   goal X").
2. **Do-not-disturb** (manual, e.g. `/mute until 8am`) → hold everything, including urgent.
3. **Quiet hours** (per weekday, owner timezone) → hold `low`/`normal`; `urgent` passes, capped at K per
   night.
4. **Budget:** delivered-today count ≥ N → hold `low`/`normal`; `urgent` passes.
5. **Low urgency** → always digest.
6. Otherwise deliver now, on the **preferred channel**: the channel you used most recently within X
   minutes (presence), else the configured default; the web UI always shows it too.

### Digest
Agenda-scheduled (uses `../ARCHIVE/autonomy/agenda-reminders-and-followups.md`), at configured times; groups held notices by
source; each entry links to the web UI. An empty digest is not sent.

### Autonomy spend cap
Before an agenda run or goal tick is admitted, check today's autonomous spend (from the ledger) against
the cap. Over cap → the run is not started, its item is re-scheduled for tomorrow, and one `normal`
notice is submitted. Interactive chat is never blocked by this cap.

### Persistence
Notices and decisions in SQLite (roadmap R3), retention-bounded; settings in the owner config section
(roadmap R1).

## Decisions for the user

| # | Decision | Recommendation |
|---|---|---|
| D1 | Defaults | Quiet hours 22:00–07:30; budget 6/day; digest 08:00; urgent cap 2/night |
| D2 | Who may mark something `urgent`? | System and approvals always; the agent only for goals/follow-ups you flagged "may interrupt" |
| D3 | Spend cap default | Off until the ledger plan's Phase 4 lands; then $1/day suggested on first enable |
| D4 | Should automation *failures* notify by default? | Yes, `normal`, coalesced per automation |

## Phases

### Phase 0 — Characterise (no behaviour change)
- Tests pinning `NotifyAll` behaviour and the `notify_user` tool contract (error = not delivered).
- **Acceptance:** `go test ./internal/core/tools/ -count=1` green.

### Phase 1 — Policy engine (pure)
- `Notice`, rules, decision record; fake clock and fake store.
- **Acceptance:** table tests for every rule incl. DST and midnight wrap of quiet hours; complexity ≤12.

### Phase 2 — Wire in (needs D1, D2, D4)
- `notify_user` → `Submit` (+ `urgency` param); agenda message delivery → `Submit`; automation failure
  notices; persistence; digest via the agenda.
- **Acceptance:** agent-loop test — `notify_user` during quiet hours is held and reported to the agent as
  "queued for digest" (not as an error, not as "delivered"); digest test delivers the held notice once.

### Phase 3 — Spend cap (needs D3 and the ledger plan's Phase 2)
- **Acceptance:** fake ledger over cap → agenda run not admitted, rescheduled, one notice submitted.

### Phase 4 — UI + Telegram controls (after `autonomy-ux-design.md` Phase 2)
- Attention settings screen, "held for digest" on Today, the "why" panel; `/mute`, `/snooze` commands
  (with the cross-channel plan).
- **Acceptance:** `npm test && npm run build && npm run test:visual`.

### Phase 5 — Docs
- SPEC-011 (attention policy), SPEC-009 (notify path), `docs/api-reference.md`.
- **Acceptance:** `./scripts/check-agent-harness.sh` green.

## Risks and non-goals
- **Holding something important** — urgency rules plus the digest guarantee nothing is lost; the Today
  view always shows held items.
- **Agent misuse of `urgent`** — D2 restricts it.
- **Non-goal:** learned/ML relevance scoring. Deterministic rules first; a relevance score can be added
  later as one more rule.

## Remaining Work
Built 2026-12-12: Phase 0 (pins), Phase 1 (`core/attention` engine), Phase 2 (wired, held store, digest loop, a Settings → Attention panel), Phase 5 in part (SPEC-009 1.20, ADR-0137, api-reference). Left: Phase 3 (spend cap; D3 and the ledger plan's Phase 2); Phase 4 (the "held" view on Today, the "why" panel, `/mute` and `/snooze` commands, after the UX design); presence routing ("the channel you used last", not decided); a producer of urgent messages (the approvals flow sends through its own path today).

**Update 2026-12-13:** live re-read on vertex after the 08:00 digest: policy on, `items: []`, no `muted_until` or `quiet_until` yet (the deployed build predates #446). Nothing was held, so delivery of a held notice is still unobserved; re-check after the next deploy only if a notice is held.

**Update 2026-12-12 (later):** the held list also says when the quiet hours end (`quiet_until`, SPEC-009 1.25).

**Update 2026-12-12 (after #443 and #444, the reminders plan closed):** built since: the read-only held list (`GET /admin/api/attention/held`, SPEC-009 1.21, Settings -> Attention) and the run "why" view (`RunReason`). The policy is **on** in vertex's settings (owner's yes) and `GET /admin/api/config` carries `attention.enabled: true` (read 2026-12-12); the held list was empty when read. Left, in order: (1) the **live check** (read again 2026-12-12 evening: policy on, digest 08:00, held list still empty; `attention.json` is not readable from here, the held endpoint is the only view; re-read after the 08:00 digest): wait for a quiet-hours `notify_user` or failure notice to be held, read the held list and `attention.json`, wait for the digest (turn off with PUT `attention: {enabled: false}`); the owner also confirms follow-up answers go through the policy (on 2026-12-12 a follow-up's failure notice went out as one email with the policy on and nothing held; the code path is the same `NotifyAllPlain` as before the policy; see `docs/learnings/autonomy.md`) (`followUpSender.Send`, `backend/internal/app/followups.go`); (2) **built 2026-12-12: `/mute [hours|90m]` and `/unmute`** (SPEC-009 1.22): they needed no Phase 1, because the slash-command registry is owner-gated on both channels already (web: signed in; connector: `fromOwner`); no `/snooze` on purpose (reminders and follow-ups have their own); a mute never holds urgent notices; (3) the spend cap: **not startable, checked 2026-12-12**: the cost ledger plan is `proposed` with all phases (0 to 6) unbuilt, and its Phase 0 needs a recorded run per paid provider; the spend cap needs its capture, store and prices first, so that plan is the next slice, and the cap defaults to none (D3) until it lands; (4) **presence routing built 2026-12-12** (ADR-0140, SPEC-009 1.26, setting `presence_minutes`, off by default; live check: write from Telegram, trigger a notice, see it arrive only there); a producer of urgent messages: **left unbuilt on purpose**: approvals keep their own path (ADR-0137: never held), and "the channel you used last" is a product choice the owner has not made; (5) a dashboard card for the held list: **left deferred**: the Autonomy UX Design plan (U1, ADR-0089) keeps core features off the dashboard and the held list is in Settings -> Attention; no card is built before its design phases. Traps: two connector addressings (`NotifyAll` takes a type, an automation notice a configured name: `attention.Notice.ByName`); `notify_user`'s manifest stays unchanged (a schema edit costs tokens each turn); no lock held across a send.
