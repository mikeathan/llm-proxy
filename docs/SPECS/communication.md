---
id: SPEC-009
title: Communication Connector System
version: "1.26"
status: stable
last_updated: 2026-12-12
constitution_references: [II.4, II.5, V]
related_specs: [SPEC-001, SPEC-006]
supersedes:
---

# SPEC: Communication Connector System

## Changelog

- **1.26 (2026-12-12)** — **Presence routing** (ADR-0140). `attention.presence_minutes` (0 = off, max 1440; 400 above) sends a notice meant for every connector to the one the owner last wrote from within that window, while the policy is on. Noted only from an owner message past the secret, owner and rate checks; in memory only. A notice that names its connector, the digest and approvals keep their targets; a failed send falls back to every connector.
- **1.25 (2026-12-12)** — **The held list says when the quiet hours end** (glance option B). `GET /admin/api/attention/held` adds `quiet_until` (RFC 3339, UTC) while the policy is on and the owner's clock is inside the quiet hours: the next time the window ends (`attention.QuietEnds`, read on the owner's zone, so DST moves it with the wall clock). It is absent outside the window and while the policy is off. The Reminders glance reads "Quiet hours until <time> · Muted until <time> · N held for the next digest" and shows the quiet part alone, so a night message that did not arrive is explained.
- **1.24 (2026-12-12)** — **Wording that stays true around a mute.** The digest marks a message held by the night limit as `source (urgent, held overnight)` (the ones worth triaging first; other reasons are the owner's own rules, so unmarked). `/unmute` replies with how many messages are still held ("2 still held for the next digest."), never a clock time, because unmuting wakes the digest loop and a due digest then goes out at once. `Service.CanMute()` lets the `/mute` preview show the policy-off refusal before sending. The Reminders page shows one line (a running mute, the held count, a link to Settings -> Attention) from the same `GET /attention/held`; no new field.
- **1.23 (2026-12-12)** — **A mute is visible and quiets the digest too.** `GET /admin/api/attention/held` adds `muted_until` (RFC 3339 UTC) only while a `/mute` runs; Settings -> Attention shows "Muted until ..." even with nothing held. While muted no digest is sent: it goes out as soon as the mute ends (or at `/unmute`) if its time has passed that day, and `Mute`/`Unmute` wake the digest loop, whose sleep ends at the mute's end (an hour at most). Urgent messages still pass.
- **1.22 (2026-12-12)** — **`/mute [hours|90m]` and `/unmute`** (slash commands, plain code, no model; registered only when the attention service exists). A mute holds normal and low messages for the digest until it ends (default 2 hours, longest 24, kept in `attention.json` as `muted_until`, so a restart keeps it); urgent messages (the system, approvals) still pass, so a mute can never hide an approval. Refused while the policy is off (nothing is held then). Their examples are never empty (a UI draws each as a button, shown while no preview text is); `/mute` previews "Would mute until HH:MM" in the person's zone, or the same refusal sending would give while the policy is off. They run for the owner only: the web chat is signed in and a connector passes `fromOwner` first, so they need no change to the sender check (cross-channel Phase 1 still widens it later). A held message waits for the next digest, not for the mute's end. There is no `/snooze` for the policy: a reminder or follow-up has its own snooze, and a second word for the same hold would only be noise.
- **1.21 (2026-12-12)** — **Held messages are readable.** `GET /admin/api/attention/held` answers `{enabled, digest_at (HH:MM, the owner's clock), items[{source, topic?, body, connector?, by_name?, reason, held_at, count}]}`, oldest first, `[]` never `null`. A policy that is off, or missing because its saved state could not be read, answers `enabled: false` and an empty list, not an error. Read only; it takes the service lock only to copy the list, and a digest being sent at that moment is not in it. No change to what is held or sent.
- **1.20 (2026-12-12)** — **Attention policy (ADR-0137), off by default.** `settings.yml` may carry `attention: {enabled, quiet_start, quiet_end, budget, digest_at, urgent_cap}` (zone: `reminders.timezone`). Off or absent, nothing changes. On, three senders pass `core/attention` before the connectors: the agent's `notify_user` from an unattended run only (always normal; a turn with the owner in the chat is never held), an automation's failure notice (normal, one a topic) and a follow-up's answer. A message in quiet hours (default 22:00 to 07:30) or after the day's limit (6) is held and arrives as one plain-text digest at the digest time (08:00), one message per connector choice, nothing sent when nothing is held; urgent passes quiet hours up to 2 a night (no sender marks one yet). `notify_user` answers `Not sent now: it is queued for the owner's digest…` for a held message (not an error). The held messages and the day's counters are in `attention.json` (200 at most, 7 days, erased by a factory reset); switching the policy off sends what was held at the next check. Not routed: reminders and other stack notices, an automation's reports, netaudit alerts, direct replies.
- **1.19 (2026-12-10)** — Sender check hardened after review. The webhook now runs **secret, lock down, parse, owner check, then the rate limit**: a message from someone
  who is not the owner (anyone who finds the bot carries Telegram's valid secret) is answered `200 ignored` without spending the connector's budget, so the owner's own
  messages cannot be made to answer 429; the log line for such a message is bounded (one a minute per connector) and no limiter key is made from the sender. **Remote
  approvals go to a private chat only** (ADR-0132 amendment): `owner_user_id` limits who can press, not who can read, so a connector whose `chat_id` is a group
  (`models.IsGroupChatID`) is never asked, with one warning in the log, and the settings form refuses the switch for a group. A press on a question that timed out or was
  answered elsewhere says so. The model's request and reason are collapsed to one line before they are sent, so a newline cannot forge a `Tool:`/`Why:` line.
- **1.18 (2026-12-10)** — Webhook upkeep. `RegisterWebhook` (the Register button and the startup re-registration) refuses an address
  `CheckWebhookAddress` would refuse, before calling Telegram, with the code in the error. Registering also sets the bot's command menu
  (`setMyCommands`: `/new` and the registered slash commands; names lowercased, entries Telegram would refuse left out), replacing a menu set in
  BotFather; a failure of the menu alone answers `menu_warning` and the webhook stays registered. The Exposure card lists each connector
  that has a registered address with the address check, the last call that passed the secret check (in memory, empty after a restart) and the
  last Verify's result, and adds a `webhook_address` attention item for an address Telegram cannot use; it never calls Telegram.
  The startup re-registration no longer sets `drop_pending_updates`: a message or button press sent while the app restarted is still delivered; the Register
  button still drops the queue (a fixed tunnel must not replay old messages).
- **1.17 (2026-12-10)** — Public webhook address (ADR-0133). Registering a Telegram webhook refuses, before calling Telegram, an address that
  is not https, uses a port other than 443/80/88/8443, or names a host the internet cannot reach (IP literal, `localhost`, no dot,
  `.local`/`.internal`/`.lan`) with `400` and `{error, code}`; a `*.trycloudflare.com` address is accepted with a `warning`. A Telegram
  refusal answers `502` with `{error, code, detail}`. `getWebhookInfo` (Verify) adds `error_code`, `last_error_date` and `allowed_updates`.
  `setWebhook` asks for `message` and `callback_query` (button presses). Codes: `dns tls timeout refused unauthorized forbidden not_found
  rate_limited server_error origin_down needs_https bad_port unreachable_address bot_token other`.
- **1.16 (2026-12-10)** — Remote approvals (cross-channel plan, Phase 3 first slice; SPEC-006 1.14). A Telegram connector with the
  setting `remote_approvals` = `on` (off by default; a Settings toggle) is sent every tool call a guardrail blocks in its
  `workspace_id`, as a plain-text message with **Approve once**, **Deny** and (only when "allow and remember" would change something)
  **Always allow** buttons. The message carries the tool, its category, the reason, and the request **shortened to 200 characters
  and left out when it looks like it holds a secret** (`tools.ContainsSecret`), because it goes to a third party. The webhook
  now also takes Telegram's `callback_query`: it is checked like a message (secret, lock down, then the owner check on the chat
  of the message the button is on and on the user who pressed it) and has its own rate-limit key, so a press that follows the
  owner's message is not refused for it. A press resolves the same wait the web prompt does (`assistant.ResolveGuardrailDecision`),
  edits the message to say what happened ("Approved once ✓", "Denied ✗", or the remembered rules and where to undo them) and
  answers the press. Whichever surface answers first wins: when the web UI answers, or the wait times out or is cancelled, the
  message is edited to say so. Button data is `g:<random token>:<a|d|p>`, never the decision ID; a token works once, belongs to one
  connector, and the table of sent buttons holds the newest 100. After a restart a press finds nothing waiting, answers "No longer
  waiting" and clears the buttons. The wait is still the agent's approval timeout (5 minutes); a longer unattended wait that does not hold
  the run lane (plan D3) is not built.
- **1.15 (2026-12-10)** — The owner check reads the sender as well as the chat. A chat ID names a group as well as a person, and every member
  of a group is in it, so a connector whose `chat_id` is a group (a negative ID) runs a message only when `owner_user_id` is set and the
  message's `from.id` equals it. With `owner_user_id` set on a private chat the sender must match too; without it a private chat behaves as
  in 1.12. A message with no sender (a channel post) is refused whenever `owner_user_id` is set or the chat is a group. A group connector
  without `owner_user_id` receives nothing: the dropped-message log line names `from_chat_id` and `from_user_id` to copy into Settings.
  Settings → Communication has the field, requires it for a negative Chat ID and keeps it when another field is edited.
- **1.14 (2026-12-10)** — Optional conversation continuity for a connector (cross-channel plan, Phase 2 first slice). The
  connector setting `continuity_hours` (a whole number of hours, 1 to 72; anything else, or absent, is off; a larger number is
  capped at 72, and the form refuses it) keeps one conversation open **per chat** (workspace, platform and chat ID): a message continues that chat's open
  conversation when the previous one was at most that long ago, and the window slides with each message. A Telegram private
  chat's ID is the person's own, so the same person stays in one conversation across the workspace's bots, and a different chat
  never shares it; recognising one person on different platforms needs linked channels (plan Phase 1, not built). Off (the
  default) is the old behaviour, a fresh conversation per message. `/new` closes the chat's open conversation, answers "Starting
  a new conversation." and is not sent to the agent; it is answered by the handler, not the command registry, because it needs the
  handler's thread state. The ID keeps the `wb_<type>_<chat>_<time>` shape. Open conversations are in memory, so a restart starts
  afresh. A message sent while the previous turn is still running cancels it (the chat service keeps one turn per workspace,
  as before); the cancelled turn's message stays in the conversation. Off by default because the recorded re-emission case with a
  small model (`webhook-fresh-sessions`) has not been replayed against it. Settings → Communication has the field.
- **1.13 (2026-12-10)** — The webhook checks the secret **before** the per-connector rate limit (1 per second). The endpoint may
  be reached from outside the LAN, and a stranger's calls without the secret spent the connector's budget, so the owner's real
  messages could answer `429` (Telegram retries, so the effect was delay). Now a call without the secret is `401` and spends
  nothing; only authenticated calls count against the limit.
- **1.12 (2026-12-10)** — `POST /api/v1/webhooks/{connector}` runs a message only when its chat is the connector's `chat_id`
  setting. The secret proves the request came from the platform, not who wrote the message, so before this anyone who found
  the bot could start agent runs. A message from another chat, or from any chat when the connector has no `chat_id`, is
  answered `200 {"status":"ignored"}` (the platform does not retry) and dropped: it reaches no command and no agent, and
  nothing is sent back, because a connector sends to its own chat, never to the sender. The log line carries the sender's chat
  ID so a mistyped `chat_id` can be found. The check follows the secret and lock down and precedes everything else, so an
  update that carries no text from a stranger is dropped too.
- **1.11 (2026-12-09)** — An agent turn and an automation follow-up started by `POST /api/v1/webhooks/{connector}` run under the
  app's lifecycle context, so shutdown or restart ends them, and the reply send has a 30 s deadline (`replySendTimeout`). The run
  length limit is still the agent loop's own global timeout.
- **1.10 (2026-12-08)** — The email connector (`type: "email"`, §7): send only, SMTP over TLS or STARTTLS, to the one address the
  owner sets. `POST /admin/api/connectors/{name}/test` sends one fixed message (step-up). A system update that adds an email
  connector or changes where one sends needs the passphrase again, and an invalid email connector is refused with `400`.
  Section numbers after 6 move down by one. [ADR-0123](../decisions/ADR-0123-email-is-sent-over-smtp-to-the-owner-only-and-its-password-is-scrubbed-by-exact-value.md).
- **1.9 (2026-11-05)** — While lock down is on, `POST /api/v1/webhooks/{connector}` checks the secret as before and then drops the
  message with `200 {"status":"locked_down"}`, so the platform does not retry it; nothing reaches the agent or a command. Outbound sends
  (alerts) are unaffected.
- **1.8 (2026-10-29)** — The inbound webhook secret is mandatory. `POST /api/v1/webhooks/{connector}` answers `401` to
  every call for an enabled connector whose `webhook_token` setting is empty (the log line names the connector); before
  this an empty secret meant an open endpoint. Telegram sends the secret as `X-Telegram-Bot-Api-Secret-Token` (any
  connector may use `X-Webhook-Token`). `POST /admin/api/connectors/{name}/webhook` `create` refuses with `400` when the
  connector has no secret, so a webhook that would be refused is never registered. A secret is created (64 hex
  characters) when a connector that names a workspace is added, edited or switched on in Settings · Communication, and
  by `app.New` at startup for an enabled connector with a registered webhook and no secret, before the connectors are
  built so their startup `setWebhook` carries it; Settings shows a warning with a "Create a secret" action for any
  inbound connector still without one.

- **1.7 (2026-10-23)** — `/run <automation>` is a registered slash command (`core/commands/run.go`), not a prefix
  the webhook checks itself: it triggers the automation in the connector's workspace, the chat gets its start line
  ("Running 'x'...", or that it is queued or skipped), and the webhook then sends the run's result as before (or a
  pointer to Pulse after 30 seconds). An unknown automation is now refused with the reason (it was logged and the
  chat still got "Running…"), and a bare `/run` gets its usage instead of going to the agent.
- **1.6 (2026-10-23)** — An inbound message is a chat turn through the same chat service as the web chat
  (`chat.Service.Run`); its answer (`ExecuteResult.Reply`) is sent back through the connector it came from. A slash
  command is answered in code; a **turn command** (`/research <question>`, `/agent <agent> <question>`, SPEC-012 1.6)
  sends its note when it has one (why it runs without helpers), then runs its question as a turn under that agent,
  with helpers when they can run. Each inbound message is still its own fresh conversation. A long answer is split by
  the connector's `Send` (Telegram: 4000 UTF-16 units, 1.2).
- **1.5 (2026-10-11)** — Reminders (SPEC-011) deliver through the same shared connector set: `CommunicationTools.Types()`
  lists the configured connector types (used to resolve the default reminder channel and to refuse a named type that is
  not configured), and `NotifyAll` is the send path.

- **1.4 (2026-10-09)** — Connector changes apply without a restart. The one shared `CommunicationTools` (agent
  `notify_user`, automation report delivery, inbound webhook) is rebuilt from config by `Reload` whenever the registry
  or the secrets change (`app.watchConnectorConfig`); previously a connector added or edited in Settings was only used
  after a restart, and deliveries failed with "connector … is not configured or enabled". Webhook re-registration
  remains a startup step.

- **1.3 (2026-10-03)** — Telegram hardening: part size is counted in UTF-16 units (Telegram's own
  measure, so emoji count twice); a 429 is retried once when `retry_after` is at most 10 s (a
  longer wait is returned as the error); transport errors no longer include the bot token in the
  request URL.

- **1.2 (2026-10-03)** — Telegram `Send` splits text over 4000 characters on line boundaries and
  retries a part as plain text when Telegram answers 400 "can't parse entities" (model-written
  text with stray `_`/`*` previously lost the whole message). Automation result delivery
  (`notify`, SPEC-007 §II.6) uses `Connector.Send` from the dispatcher; it is system-side, like
  the inbound reply path in 1.1, not agent egress.

- **1.1 (2026-09-06)** — Connector SEND gating under host network policy
  (SPEC-006 §II.7). Agent-initiated sends — the `notify_user` tool (including
  auto-reply and triggered messages issued *through the tool loop*) — are agent
  egress: when the effective network scope is none (host `sandboxing.network`
  off, or an automation grant of none), `notify_user` is hidden from the schema
  and denied synchronously, never routed to the approval flow. Inbound webhook
  receipt is server-side and unaffected (Constitution I.4); replies delivered to
  the *initiating* chat by the webhook handler (auto-reply to the inbound
  message, `/run` result replies) ride the guarded connector client as part of
  the inbound conversation flow and are exempt — the destination is the operator
  who initiated the message. A per-run `lan`/`internet` grant re-enables
  `notify_user` within the host ceiling.

## I. Intent

The agent needs the ability to send notifications, reports, and summaries to external platforms (Telegram, Slack, Discord, email, etc.) as part of its tool-use loop. The communication system must be generic — adding a new platform must require no struct changes, only a new `Connector` interface implementation and a new case in the registry switch.

A separate tool (`notify_user`) is registered in the tool system. When the agent calls it, the tool dispatches to all enabled connectors. This separation keeps the tool layer stable while connectors evolve independently.

The enabled connectors are built from the registry and secrets (`buildConnectors`) into one shared `CommunicationTools`, and rebuilt on every registry or secrets change, so a connector added, disabled or re-keyed in Settings is used by the next send. Connectors must therefore be cheap to construct and own no goroutines or long-lived resources: a replaced instance is dropped, not closed.

## II. Functional Requirements

### 1. Connector Interface

```go
type Connector interface {
    Name() string
    Send(ctx context.Context, message string) error
}
```

- `Name()` returns a human-readable platform name (e.g. `"Telegram"`, `"Slack"`). Used for error attribution in logs.
- `Send()` transmits the message to the external platform. Must be context-aware for cancellation and timeouts.

### 2. Config Model

`CommunicationConfig` uses a map of named connectors:

```go
type CommunicationConfig struct {
    Connectors map[string]ConnectorConfig `json:"connectors"`
}

type ConnectorConfig struct {
    Type      string            `json:"type"`      // e.g. "telegram"
    Enabled   bool              `json:"enabled"`
    Settings  map[string]string `json:"settings"`  // type-specific key-value pairs
    SecretRef string            `json:"secret_ref,omitempty"` // key in SecretsStore
}
```

- The map key is a user-assigned name (e.g. `"my-telegram"`, `"alerts-channel"`).
- `Settings` is a generic key-value bag. Each connector type documents its expected keys (e.g. `chat_id` for Telegram).
- `SecretRef` references a secret in the `SecretsStore` at path `("connector", name)`.

### 3. Connector Type Constants

Connector type strings are typed constants in `models/config.go`:

```go
const (
    ConnectorTypeTelegram = "telegram"
    ConnectorTypeEmail    = "email"
)
```

New connector types are added as new constants.

### 4. Tool Registration

The existing `notify_user` tool (manifests/communication.json) dispatches to all connectors:

```
Tool: notify_user
Arguments: { "message": string }
Category: communication
Behavior: iterates all connectors in CommunicationTools.connectors, calls Send() on each.
Return: "Notification sent successfully" on success; combined error on partial/full failure.
```

No agent loop changes — the tool is registered and called via the standard `execute_tool` flow (SPEC-001 §3).

### 5. Connector Initialization

In `registry.go`, `initCommunicationTools()` reads the config map and creates connectors:

```go
for name, cfg := range reg.Communication.Connectors {
    if !cfg.Enabled { continue }
    switch cfg.Type {
    case models.ConnectorTypeTelegram:
        token := secrets.GetSecret("connector", name)
        chatID := cfg.Settings["chat_id"]
        if token == "" || chatID == "" { continue }
        comm.AddConnector(name, tools.NewTelegramNotifier(token, chatID, network.HTTPClient()))
    default:
        log.Warn("unknown connector type", "name", name, "type", cfg.Type)
    }
}
```

- Each connector receives `network.HTTPClient()` for outbound HTTP (CONSTITUTION §5 compliance).
- Secrets are read per-connector at path `("connector", name)`, not a global `"communication"` path.

### 6. Telegram Connector

`TelegramNotifier` sends messages via the Telegram Bot API:

| Field | Source |
|-------|--------|
| Token | `SecretsStore.GetSecret("connector", name)` — injected via constructor |
| ChatID | `cfg.Settings["chat_id"]` — from config map entry |
| HTTP Client | `network.HTTPClient()` — from `NetworkTools` |

Implementation details:
- POST to `https://api.telegram.org/bot{token}/sendMessage`
- Form-encoded body with `chat_id`, `text`, `parse_mode=Markdown`
- Parts over 4000 UTF-16 units are split on line boundaries (a single longer line is hard-split);
  a 400 "can't parse entities" reply is retried once without `parse_mode`; a 429 with
  `retry_after` <= 10 s is retried once after that wait
- Response body read (up to 1KB) on error for diagnostic detail
- Uses injected `*http.Client`, never `http.DefaultClient`

### 7. Email Connector

`EmailNotifier` (`core/tools/notifiers/email.go`) sends one plain-text message to the owner's own address through the owner's SMTP account. Send only: nothing is read, there is no inbound path (an email connector has no `webhook_token` or `workspace_id`, and the save refuses them).

| Field | Source |
|-------|--------|
| Password | `SecretsStore.GetSecret("connector", name)`, a stored secret; never in settings |
| host, port, security, username, from, to | `cfg.Settings`, validated by `models.ParseEmailSettings`; no other key is accepted, so there is no Cc, Bcc or Reply-To |
| Dial | `network.DialContext()` (the guarded dial); the egress allow-list is asked first when the egress proxy runs |

- **Always encrypted.** `security` is `tls` (implicit, default port 465) or `starttls` (default 587; the server must offer it, or nothing is sent). TLS 1.2 or newer; the certificate is verified against the host name. Any other value is refused, never read as plaintext.
- **Fixed errors.** A failure is one of a short list of fixed sentences (`EmailReason`); a mail server's reply, which can quote the password, is never passed on. A refused sign-in is a `ToolUnavailableError` and is not retried; a connection failure or a 4xx reply is retried once after 2 seconds.
- **Limits.** 30 sends an hour and 200 a day per connector (package-level state, so a rebuild does not reset it), a 256 KiB message cap, a 45 second session deadline; cancelling the context closes the connection.
- **Message.** Built in code: `Date`, `From`, `To`, a `Subject` of "Notification: " and the first line of the text (control characters removed, 100 characters at most), a `Message-ID`, and a quoted-printable UTF-8 plain-text body.
- **Password scrubbing.** The factory registers the password with `tools.RegisterExactSecret`; `RedactForRecording` and the notifier's errors scrub it by exact match, and a rebuild forgets the passwords of connectors that are gone.
- **Logging.** One line per send: connector name, size and result. Never the text, the subject or an address.
- **Test.** `POST /admin/api/connectors/{name}/test` (step-up) sends the fixed message `connectorTestMessage` and answers `200 {"status":"sent"}`, or `502` with one fixed sentence; `409` when the connector is not built, `400` for another type.
- **Redirect needs the passphrase.** `SystemUpdateChangesWhatRuns` is true when an update adds an email connector, turns one on, or changes any of its settings.

### 8. Error Handling

- `NotifyAll()` collects errors from all connectors into a combined error.
- Each error is attributed to the connector name + platform name (e.g. `"my-telegram (Telegram): ..."`).
- Partial failures do not block other connectors — all connectors are attempted.
- A connector with missing credentials (empty token or chat_id) is silently skipped at init time.

## III. Architecture

```
registry.json "communication" block
        │
        ▼
initCommunicationTools()          (registry.go)
        │
        ├── for each Connectors[name]:
        │   ├── check Enabled
        │   ├── switch on Type → instantiate connector
        │   │   └── TelegramNotifier (token + chatID + httpClient)
        │   └── AddConnector(name, connector) → CommunicationTools.connectors map
        │
        ▼
LocalToolRegistry.Communication    (registry.go)
        │
        ▼
registerCommunicationTools()       (registry.go)
        │
        ├── tool: notify_user
        └── handler: r.Communication.NotifyAll(ctx, args.Message)
                │
                ▼
        CommunicationTools.NotifyAll()
                │
                ├── range over connectors map
                └── conn.Send(ctx, message)
```

### Data Flow

```
Agent calls notify_user({"message": "..."})
    → tool execution (tool_exec.go)
    → handler in registry.go
    → CommunicationTools.NotifyAll(ctx, message)
    → TelegramNotifier.Send(ctx, message)
    → POST to Telegram API via NetworkTools HTTP client
    → return success/error back through tool call chain
```

### Config Persistence

- Stored in `registry.json` under `communication.connectors`.
- Admin API exposes via `AdminSystemHandler` (read) and `SystemUpdatePayload` (write).
- Frontend Communication Settings panel reads/writes through the admin API.

## IV. CONSTITUTION References

| Section | Requirement | Compliance |
|---------|-------------|------------|
| II.4 | Tool call format (XML) | Unchanged. `notify_user` uses existing tool schema. |
| II.5 | System prompt stability | Unchanged. Tool descriptions auto-generated. |
| V | Network I/O via NetworkTools | Telegram uses `network.HTTPClient()`, never `http.DefaultClient`. |

## V. Related SPECs

| SPEC | Relationship |
|------|-------------|
| SPEC-001 | Agent loop orchestrates tool calls including `notify_user`. |
| SPEC-006 | Communication guardrails (review caps, require_review) apply to `notify_user`. |

## VI. Future Work (Phase 2+)

- **Inbound webhook**: Receive messages from external platforms (e.g. Telegram Bot webhook -> inject into active session).
- **`check_incoming_messages` tool**: Poll-based inbound for agents to check for user updates.
- **Additional connector types**: Slack, Discord, etc. — each needs a `Connector` implementation and a switch case.
- **Email**: OAuth sign-in for providers that stop accepting app passwords, a provider preset table, a relay's HTTPS API as a second backend.
