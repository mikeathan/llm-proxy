---
status: proposed
date: 2026-12-10
last_reviewed: 2026-12-10
related_specs: [SPEC-009, SPEC-006, SPEC-003]
constitution_references: [I.4]
related_plans: [../autonomy/cross-channel-conversations-and-remote-approvals.md, admin-api-authentication.md]
evidence: Facts read in the code on 2026-12-10 (pointers below). Nothing is built; no tunnel product is chosen.
---

# Reaching the service from outside the LAN (Tailscale or a tunnel)

**Status:** proposed. Why: Telegram's `setWebhook` needs a public HTTPS URL, and the owner wants the assistant (and later
remote approvals, see the cross-channel plan) away from home. Today the service is LAN only.

## Facts (verified in code, 2026-12-10)

| Fact | Where |
|------|-------|
| `Guard` (Host allow-list, Fetch-Metadata) covers only `/admin/` and `/admin/api/`; `/v1` and the webhooks are untouched. A tunnel hostname needs no entry on the admin Host list for Telegram to arrive, and the same hostname reaches the admin UI unless the tunnel's path rules stop it. | `transport/http/guard.go` (`adminPrefix`, `Guard`) |
| Nothing trusts a source address. A tunnel connects from `127.0.0.1`; `X-Forwarded-Proto` is believed only from `server.trusted_proxies` (empty by default), so behind a tunnel a request is not seen as HTTPS and every client shares one address. | `transport/http/proxy.go` (`IsHTTPS`, `fromTrustedProxy`); wired in `internal/app/routes.go:90` |
| The webhook needs the secret, then the chat check, then the per-connector limit (secret before limit since SPEC-009 1.13). | `handlers/webhook_handlers.go` (`acceptedConnector`, `fromOwner`) |
| A call without the secret answers `401` every time but logs at most one warning a minute per connector (built, SPEC-009 1.13). | `handlers/webhook_handlers.go` (`warnUnauthenticated`) |
| `/v1/` needs a bearer model key **only once the first inference key exists**; until then it is open. The admin API needs sign-in (compulsory). The webhooks and the UI shell are not covered by either. | `transport/http/authenticate.go` (`AuthenticateWith`, `authenticateInference`) |
| Registering the webhook is built: `WebhookPanel.vue`, `RegisterWebhook`, and a re-registration at startup. | `toolregistry/registry.go:305` (`scheduleWebhookReregistration`), `frontend/src/components/settings/WebhookPanel.vue` |
| Nothing registers Telegram's command menu (`setMyCommands` is not called anywhere). | grep, 2026-12-10 |

## Decisions for the owner

- **O1. Which path: decided 2026-12-10.** Both public paths are supported: Cloudflare Tunnel and Tailscale Funnel (Telegram must reach a
  public https address; plain Tailscale is private and cannot be reached by Telegram). The app guides and checks, it does not run the
  tunnel ([ADR-0133](../../decisions/ADR-0133-the-app-guides-and-checks-the-public-tunnel-for-webhooks-and-does-not-run-it.md)).
- **O2. `/v1` through the tunnel: no.** The tunnel exposes only `/api/v1/webhooks/`; the guide says so and `/admin` stays closed by the host allow-list.

## Phases (each its own change)

1. ~~Tunnel path rules, docs~~ **Built** as [the guide](../../guides/webhook-tunnels.md) plus an in-page guide with copyable steps; original scope: an allow-list of `/api/v1/webhooks/*`, everything else refused at the tunnel; a runbook in
   `docs/` for the chosen product, and the `server.trusted_proxies` value to set (the tunnel's loopback address) so HTTPS is seen.
2. ~~Bound the unauthenticated log line~~ **Built** (one warning a minute per connector; `TestWebhookHandler_CallsWithoutTheSecretLogABoundedNumberOfWarnings`).
3. **Webhook registration against the public URL:** already built (see the facts); the work is only to put the public URL in the connector's `webhook_url` and check the panel reports it registered.
4. **Live check** on vertex through the tunnel: a message from the owner's chat arrives; a wrong secret gets `401`; `/admin/` is refused.

## Remaining Work

- [x] Owner: O1 and O2 decided (above).
- [x] Address validation, error codes, in-page guide, user guide (v0.204.0).
- [ ] Phase 4, the live check on vertex once it has https: set up each tunnel from the guide, Register, send a message from the owner chat, send with a wrong secret (expect 401), open `/admin/` through the tunnel host (expect 421), and break the setup on purpose (wrong port, stopped tunnel) to read the explanations.
