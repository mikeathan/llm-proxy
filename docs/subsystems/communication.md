---
subsystem: communication
specs: [SPEC-009]
---

# Communication connectors

Outbound messages and inbound webhooks (Telegram and others), auto-reply and channel conversations.

Start here, then open only what the task needs.

| | |
|---|---|
| **Contract (current behavior)** | [SPEC-009](../SPECS/communication.md) |
| **Code** | `backend/internal/core/tools/communication.go`, `backend/internal/transport/http/handlers/webhook_handlers.go`, `backend/internal/core/remoteapprovals/` (blocked tool calls on the phone) |
| **Architecture** | [map](../architecture/map.md) · [contracts](../architecture/contracts.md) · [checklists](../architecture/checklists.md) · [pitfalls](../architecture/pitfalls.md) — search pitfalls for: connector, webhook, telegram |
| **Decisions (why)** | [ADR-0140](../decisions/ADR-0140-a-broadcast-notice-goes-to-the-connector-the-owner-last-wrote-from-and-only-within-a-window-the-owner-sets.md) A broadcast notice goes to the connector the owner last wrote from; [ADR-0134](../decisions/ADR-0134-the-app-detects-and-confirms-the-tls-front-end-for-the-admin-pages-and-does-not-run-it.md) The app detects and confirms the TLS front end for the admin pages and does not run it; [ADR-0133](../decisions/ADR-0133-the-app-guides-and-checks-the-public-tunnel-for-webhooks-and-does-not-run-it.md) The app guides and checks the public tunnel for webhooks and does not run it; [ADR-0132](../decisions/ADR-0132-a-blocked-tool-call-can-be-answered-from-the-phone-through-an-opted-in-connector-with-the-request-shortened-and-secrets-left-out.md) A blocked tool call can be answered from the phone (proposed)<br>[ADR-0072](../decisions/ADR-0072-a-stack-hands-the-core-a-structured-notice-and-the-core-words-and-sends-it.md) A stack hands the core a structured notice and the core words and sends it (proposed)<br>[ADR-0123](../decisions/ADR-0123-email-is-sent-over-smtp-to-the-owner-only-and-its-password-is-scrubbed-by-exact-value.md) Email is sent over SMTP to the owner only, and its password is scrubbed by exact value; [ADR-0137](../decisions/ADR-0137-the-attention-policy-is-an-opt-in-gate-on-three-senders-off-it-sends-exactly-as-before.md) The attention policy is an opt-in gate on three senders; off, it sends as before |
| **Open plans (next)** | [`cross-cutting/admin-proxy-setup.md`](../PLANS/cross-cutting/admin-proxy-setup.md)<br>[`cross-cutting/connector-auto-reply.md`](../PLANS/cross-cutting/connector-auto-reply.md)<br>[`cross-cutting/outside-the-lan-access.md`](../PLANS/cross-cutting/outside-the-lan-access.md)<br>[`cross-cutting/sender-check-and-close-out-handoff-2026-12-10.md`](../PLANS/cross-cutting/sender-check-and-close-out-handoff-2026-12-10.md) (first deploy check)<br>[`autonomy/cross-channel-conversations-and-remote-approvals.md`](../PLANS/autonomy/cross-channel-conversations-and-remote-approvals.md)<br>[`cross-cutting/sources-and-more-connectors.md`](../PLANS/cross-cutting/sources-and-more-connectors.md)|
| **Learnings (tried before)** | [`learnings/communication.md`](../learnings/communication.md) — read before proposing an approach |
| **Evidence (audits, evals)** | _none yet_ |
| **Skills** | [`connector-patterns`](../../.agents/skills/connector-patterns/SKILL.md) |
| **Guides** | [Receiving Telegram messages through a tunnel](../guides/webhook-tunnels.md) |
| **Archived plans** | others by topic in [`ARCHIVE/README.md`](../PLANS/ARCHIVE/README.md) |
