---
subsystem: communication
last_updated: 2026-10-26
---

# Learnings — Communication connectors (SPEC-009)

What was tried and what happened. Read before proposing an approach in this area; add a line when a run,
eval, audit or merged phase teaches something (newest last within each section). Format and rules:
[`README.md`](README.md).

## Dead ends — do not retry without new evidence

_None recorded yet._

## Root causes and fixes that held

- 2026-10-29 — An empty `webhook_token` meant an open webhook (`webhook_handlers.go`, E8 in the admin-auth design). Made
  mandatory (v0.19.0). Traps: the UI saves the whole `communication` block, so a secret created only on the server
  would be wiped by the next Settings save; the secret is therefore created in the UI form (and at startup, before
  connectors are built, for already-registered webhooks), never by the `create` action. Changing a secret needs a
  second step, Register, to tell Telegram; until then Telegram's calls fail with 401 and it retries.
- 2026-12-08 — **Tried:** a relay's HTTPS API as the first email transport, expecting to send to the owner with no domain → **Resend's test sender (`onboarding@resend.dev`) reaches only the account's own address; real sending needs a verified domain** (its knowledge base, read as a search result). **Lesson:** SMTP through a dedicated mailbox serves every owner; check a relay's own page before building on "no domain needed". Evidence: [ADR-0123](../decisions/ADR-0123-email-is-sent-over-smtp-to-the-owner-only-and-its-password-is-scrubbed-by-exact-value.md).
- 2026-12-08 — **Tried:** the existing secret mask for an app password → **`MaskKey` showed the first and last four characters of any secret over eight, so a 16-character password was half readable from `GET /admin/api/secrets/tools`**; patterns also cannot find a password with no prefix. **Lesson:** a mask shows ends only for a long secret (32+), and a connector registers its password for exact-value scrubbing (`tools.RegisterExactSecret`). Evidence: `platform/storage/masking.go`, `core/tools/redact_exact.go`.
- 2026-12-08 — **Built:** the email form's setup help (`EmailSetupHelp.vue`, presets in `frontend/src/constants/emailProviders.ts`): Gmail, iCloud, Fastmail and Yahoo, each with "Use these settings", which fills only server, security and port (never the account, password or recipient). Outlook.com and Microsoft 365 are listed as not supported (no OAuth, ADR-0123). **Evidence level:** the hosts and ports come from provider help pages read as search results; Gmail was proven by a real send, iCloud and Fastmail match the providers' own pages, **Yahoo rests on third-party guides only**. Two links are in the help (Gmail and Apple); the others are menu paths in words so a moved page cannot leave a dead link. **Trap:** the help is a child of the form's auto-fit grid, so it must be `col-span-full` or it squeezes into one column on desktop and breaks "port 587" across lines (caught in the visual baseline).
- 2026-12-09 (service review S2, `service-review-fixes`): **Webhook turns ran on `context.Background()`**, so shutdown did not end them and a reply send could hang forever. The old `execCtx` comment said the context was tied to the workspace, which was wrong. Now the handler takes `Root func() context.Context` (`AppCtx.RootContext`) and the send gets a 30 s `WithTimeout`. No separate run timeout was added, because the agent loop's `GlobalTimeout` already limits run length (`webhook_handlers.go`).
- 2026-12-10 (cross-channel Phase 0, v0.200.0): **A secret that only proves "from Telegram" lets any user of the bot start agent runs.** The webhook never compared the sender's chat with the connector's `chat_id`; it does now (`fromOwnerChat`, SPEC-009 1.12). Traps: (1) the plan said to send a fixed reply to the stranger, but `Connector.Send` goes to the configured chat, so that reply would have reached the owner; the stranger gets `200 ignored` (a non-200 makes Telegram retry) and a log line with their chat ID. (2) A connector without `chat_id` is never built for sending (`notifiers/telegram.go` init), so an empty `chat_id` refuses everyone; it cannot lock out a working setup. (3) Compare whole strings: a prefix match would let chat `421` in for `42`. (4) Read before exposing the service beyond the LAN through a tunnel: this check and the mandatory secret are what protect the one public route.
