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
