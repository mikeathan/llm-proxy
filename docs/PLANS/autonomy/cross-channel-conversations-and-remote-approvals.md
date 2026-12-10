---
status: partial
date: 2026-10-04
last_reviewed: 2026-10-04
related_specs: [SPEC-009, SPEC-006, SPEC-001, SPEC-003]
constitution_references: [I.4, II.2, II.10, II.14, III.2, IV.1, IV.2, V.1, V.2, V.3]
related_plans: [autonomy-roadmap.md, attention-policy.md, ../cross-cutting/connector-auto-reply.md, ../cross-cutting/webhook-fresh-sessions.md, ../cross-cutting/admin-api-authentication.md]
---

# Cross-Channel Conversations and Remote Approvals (milestones M1 + M3)

**Status:** partial. Phase 0 (the sender check) is built, v0.200.0; later phases need D1–D4.

## Why this plan exists

Three problems, one surface (Telegram today, more connectors later):

1. **Anyone can drive the agent through the bot.** The inbound webhook verifies that a request came from
   *Telegram* (secret header), but never checks *who* sent the message. Anyone who finds the bot's
   username can start agent runs in the configured workspace, with whatever tools that workspace allows.
2. **No continuity.** Every inbound message starts a brand-new session; the assistant forgets the message
   you sent a minute ago, and a conversation started in the web UI cannot be continued on the phone.
3. **Blocked actions wait for a browser.** Guardrail approvals can only be answered in the web UI. An
   unattended run that hits a blocked call waits (default 5 minutes) and is then denied — autonomy stops
   the moment you are away from the desk.

| User benefit | Service benefit |
|---|---|
| Only *you* can talk to your assistant through Telegram. | Closes an unauthenticated path to agent runs (terminal, filesystem, network tools). |
| One conversation: start on the phone, continue at the desk, and back. Replies to reminders and goal questions land in context. | One owner identity used by the attention policy (where to deliver) and goals (who to ask). |
| Approve / Deny / Always allow from your phone, with buttons. | Unattended runs and goals keep moving safely; guardrails are unchanged — only *where* you can answer grows. |

## Ground truth (verified in code, 2026-10-04)

| Fact | Source |
|---|---|
| Webhook auth: optional `webhook_token` compared against `X-Telegram-Bot-Api-Secret-Token`; **the sender's chat ID is never compared with the configured `chat_id`** | `backend/internal/transport/http/handlers/webhook_handlers.go:66-99` |
| Inbound parsing reads only `message.text` and `message.chat.id`; button presses (`callback_query`) produce an empty message and are ignored | `webhook_handlers.go:252-275`, `:84-88` |
| Every inbound message gets a fresh session `wb_{type}_{chat}_{timestamp}` — deliberately, because some models (Qwen) re-emitted previous answers when they inherited history | `webhook_handlers.go:225-235`; `../cross-cutting/webhook-fresh-sessions.md` |
| Agent replies run in a goroutine with `context.Background()` (not tethered to the app root context) | `webhook_handlers.go:191`, `:196`, `:216` — Constitution II.2/II.14 |
| Inbound runs pass `Timezone: "UTC"` regardless of the user | `webhook_handlers.go:181` |
| Connector interface is text-only: `Send(ctx, message)`; optional capability interfaces already exist as a pattern (`WebhookAware`) | `backend/internal/core/tools/communication.go:15-28` |
| Guardrail approval: `GuardrailDecisionStore` keeps pending decision channels keyed by `DecisionID`; the agent waits on the channel or ctx; a timed-out decision keeps a tombstone so a late "allow & remember" still persists an override | `backend/internal/core/assistant/agent.go:330-470` |
| Decision shape: `{Allow, Persist}` | `backend/internal/core/assistant/agent_events.go:123-126` |
| Default approval wait: 5 minutes, configurable (`guardrail_approval_timeout_seconds`); the comment at `agent.go:449-451` still says "60s" (stale) | `agent.go:62`; `backend/internal/transport/http/handlers/admin_handlers.go:167`, `:404` |
| Web UI answers via `POST /admin/api/conversation/guardrail-decision` | `backend/internal/app/routes.go:263` |
| The approval wait happens inside the run, which holds its run-lane slot (for local models, the only slot) | `backend/internal/core/automation/admission.go:44-60` (the lane job runs `executeAutomation`) |
| The active auto-reply plan's Future Work already lists "multiple chat IDs per connector" | `../cross-cutting/connector-auto-reply.md` → Future Work |

## Design

### Owner identity and channel links
- Owner config section (roadmap R1) holds **linked channels**: `{connector, chat_id, verified_at}`.
- **Linking flow:** Settings → Channels → "Link Telegram" shows a one-time code; you send `/link <code>`
  to the bot; the chat is linked. Existing configs migrate their configured `chat_id` as already linked.
- **Inbound rule:** a message from an unlinked chat gets one fixed reply ("This assistant is private.")
  and never reaches the agent; rate-limited and logged.

### Conversation continuity
- Inbound messages from a linked channel continue the owner's **active thread**: the session you used
  most recently on any channel if it was active within T hours, else a new thread. `/new` forces a new
  thread; the web UI shows the channel of every message.
- **Addressing the earlier reason for fresh sessions:** the history is not replayed raw. Continuity uses
  the existing context machinery — sieve, progress ledger, hot memory — and a regression test with the
  recorded Qwen case from `../cross-cutting/webhook-fresh-sessions.md` must pass before continuity is on by default.
  Continuity can be disabled per model (D2).
- Replies are sent to the channel the message came from; *proactive* messages go where the attention
  policy says.

### Interactive connectors
A new optional interface, following the `WebhookAware` pattern so `Connector` stays unchanged:
```go
type InteractiveSender interface {
    SendWithActions(ctx context.Context, message string, actions []Action) (messageRef string, err error)
    UpdateMessage(ctx context.Context, messageRef, message string) error // "Approved ✓"
}
```
Telegram implements it with inline keyboards; inbound `callback_query` is parsed, acknowledged
(`answerCallbackQuery`) and dispatched. Callback data carries a short opaque token (Telegram limits it
to 64 bytes) that maps to the `DecisionID` server-side.

### Remote approvals
- On `guardrail_blocked`, besides the existing UI event, the approval is submitted to the attention policy
  as an `urgent` notice with actions **Approve once / Deny / Always allow** (= `{Allow, Persist}`).
- A button press from a **linked** chat resolves the same `GuardrailDecisionStore` entry as the web UI;
  whichever answers first wins, and the other surface updates ("approved from Telegram"). Presses from
  any other chat are rejected.
- **Longer waits without blocking the GPU** (D3): for unattended runs the approval wait can be longer
  than 5 minutes, but a run waiting for a human must not hold the only local slot all night. v1: a
  separate, longer timeout for unattended runs plus a lane-release rule is investigated in Phase 3;
  if releasing the slot mid-run is not feasible, the run is cancelled at timeout and its goal/agenda
  item is rescheduled after the decision arrives (the decision is persisted via the existing tombstone).

## Decisions for the user

| # | Decision | Recommendation |
|---|---|---|
| D1 | Continuity window T | 6 hours |
| D2 | Continuity default for models that misbehaved before | On by default; off per model in model settings; the regression test gates the default |
| D3 | Unattended approval wait | 30 minutes, then cancel and reschedule (Phase 3 decides whether the lane slot can be released while waiting) |
| D4 | "Always allow" from Telegram | Allowed, but the confirmation message names exactly what was allowed and links to undo it in Settings |

## Phases

### Phase 0 — Inbound security and hygiene (built 2026-12-10, v0.200.0; no decision needed)
**Built:** the `chat_id` check (SPEC-009 1.12). The context tethering and the owner timezone were already done (SPEC-009 1.11, `agentTimezone`), and the stale "60s" comments are corrected. **Not built, by decision:** a fixed reply to a stranger, because a connector sends only to its configured chat, so the reply would reach the owner; the sender is logged instead. Rate limit: the existing per-connector one.
- Reject messages whose chat ID is not the connector's configured `chat_id` (later: linked channels);
  fixed reply + log + rate limit.
- Tether `runAgentReply`/`replyToChat` to the application root context (II.2/II.14).
- Pass the owner timezone instead of `"UTC"` (falls back to server local until roadmap R2 lands).
- Fix the stale "60s" comment in `agent.go`.
- **Acceptance:** handler tests — message from another chat ID → no agent run, fixed reply; configured
  chat → unchanged behaviour; `go test ./internal/transport/http/handlers/ -run Webhook -count=1`;
  `go test -race` on the handler package (goroutine lifecycle changed).

### Phase 1 — Owner identity and linking
- Owner config section, linking flow, migration of existing `chat_id`.
- **Acceptance:** tests for link with valid/expired/reused code; restart keeps links (atomic write, III.2).

**Phase 1 design note (2026-12-10, not built; it changes the one sender check, a SPEC-009 contract, so it needs the owner's go-ahead).**
Keep `fromOwner` as the only decision. Replace its `chat_id` + `owner_user_id` compare with "this (platform, chat, user) is in the owner's linked set". Linking:
the owner asks for a code in the web UI (single-use, 10 minutes, stored hashed), sends `/link <code>` from the new chat, and the webhook, having passed the
secret, adds that (platform, chat_id, user_id). Until the code arrives the chat is still a stranger and gets no reply. The set lives in the registry through the
atomic write; the existing `chat_id`/`owner_user_id` become the first entry on load (no data change). Tests: valid, expired, reused, wrong chat, a restart
keeps the links, a group needs the user. Only Telegram receives messages today (the email connector sends only), so "across platforms" has no second platform yet.

### Phase 2 — Conversation continuity (needs D1, D2; first slice built 2026-12-10, v0.201.0, off by default)
**Built:** `continuity_hours` per connector (D1: 6 is the recommended value; a Settings → Communication field), `/new`, in-memory threads keyed per chat (`handlers/webhook_threads.go`); the same chat on several Telegram bots shares one. **Not built:** one thread across different chats or platforms (needs Phase 1 linked channels: a thread per workspace was tried and rejected, it would mix two people's history), the channel tag in the UI (Phase 4), the Qwen replay that gates a default of on (D2), a persisted thread.
- Active-thread resolution, `/new`, channel tag on messages, Qwen regression test from recordings.
- **Acceptance:** record-replay test — two Telegram messages 5 min apart share a session and the second
  answer uses the first; the recorded re-emission case does not reproduce.

### Phase 3 — Interactive connectors and remote approvals (needs D3, D4; first slice built 2026-12-10, v0.203.0)
**Built:** `tools.InteractiveSender` and its Telegram methods, the `callback_query` branch in the webhook, `remoteapprovals.Service` (opt-in `remote_approvals`, a bus tap, single-use tokens, stale-press handling, the message following a web answer or a timeout), `assistant.ResolveGuardrailDecision`, a Settings toggle. D4 as recommended: Always allow is offered when there is something to remember, and the answer names the rule and where to undo it. **Not built:** D3 (a 30-minute unattended wait that frees the run lane; the wait is the existing 5 minutes), persisting the pending table, a per-workspace "skip while the web UI is open", approvals for connectors other than Telegram.
- `InteractiveSender`, Telegram inline keyboards, `callback_query` parsing, decision routing, cross-surface
  update, unattended timeout/reschedule (and the lane-release investigation).
- **Acceptance:** test — blocked tool → Telegram receives buttons; press from linked chat resolves the
  decision and the web UI prompt is invalidated; press from another chat rejected; timeout → run cancelled
  and item rescheduled; `go test -race ./internal/core/assistant/ ./internal/transport/http/handlers/`.

### Phase 4 — UI (after `autonomy-ux-design.md` Phase 2)
- Channels screen (link/unlink/mute), channel badges in the conversation, "approved from Telegram" state.
- **Acceptance:** `npm test && npm run build && npm run test:visual`.

### Phase 5 — Docs
- SPEC-009 (sender verification, interactive connectors, continuity — replaces the fresh-session rule),
  SPEC-006 (remote decisions), SPEC-011 (owner identity), mark `../cross-cutting/connector-auto-reply.md`
  as amended by this plan, `docs/api-reference.md`.
- **Acceptance:** `./scripts/check-agent-harness.sh` green.

## Risks and non-goals
- **Lockout** after Phase 0 if `chat_id` is misconfigured — the fixed reply tells the sender their chat
  ID so the owner can fix the setting; the web UI is unaffected.
- **Context pollution** from continuity — bounded by the sieve and window; `/new` is always available.
- **Non-goal:** multiple people per assistant, group chats, other connector types (each new connector
  implements the same interfaces later).

## Remaining Work
Phases 1–5. Phase 0 is built (2026-12-10). Phase 1's linked channels replace the single `chat_id` compare in
`fromOwner` (`webhook_handlers.go`, was `fromOwnerChat`); keep that one function as the only place the sender is decided.

**Design constraint, 2026-12-10: the service will later be reachable from outside the local network** (a Tailscale or a Cloudflare tunnel; a
follow-up plan, not written). The webhook is then the first public surface, so keep it safe without relying on the LAN: the secret is
mandatory, the sender is checked, nothing is sent to a stranger, and the per-connector rate limit applies. A tunnel must expose
only `/api/v1/webhooks/*` and keep `/admin/api` on the private side (see the admin-auth plan). Phases 1 to 3 add no route that
skips the secret or the sender check. Telegram's `setWebhook` also needs a public HTTPS URL, which the tunnel would give.
Facts read in the code on 2026-12-10, for that follow-up plan (pointers, not fixes):
- `Guard` (Host allow-list, Fetch-Metadata) applies only to paths under `/admin/` (`transport/http/guard.go:20`, `:41`), so a tunnel
  hostname does not need to be on the admin Host list for Telegram's calls to arrive; the same hostname would reach the admin
  UI too unless the tunnel's path rules stop it.
- Nothing grants trust by source address (no loopback or LAN check in `transport/http`). A tunnel connects from `127.0.0.1`,
  and `X-Forwarded-Proto` / `X-Forwarded-For` are believed only from `server.trusted_proxies` (`proxy.go:20`, `:33`, `:88`): empty
  by default, so behind a tunnel the connection is not seen as encrypted and every client shares one address until it is set.
- **Fixed 2026-12-10 (SPEC-009 1.13):** the secret is now checked before the per-connector rate limit, so calls without it spend none of the budget (`acceptedConnector`; test `TestWebhookHandler_CallsWithoutTheSecretDoNotSpendTheRateLimit`). The plan for the exposure itself is `../cross-cutting/outside-the-lan-access.md`.
