---
id: ADR-0133
title: The app guides and checks the public tunnel for webhooks and does not run it
status: proposed
date: 2026-12-10
subsystems: [communication]
supersedes:
superseded_by:
---

# ADR-0133: The app guides and checks the public tunnel for webhooks and does not run it

## Context
Telegram delivers webhooks only to a public https address (ports 443, 80, 88, 8443). A home server has none. Two tunnels fit: Cloudflare
Tunnel and Tailscale Funnel. The person must be able to set one up, and read why it fails, without knowing either product.

## Decision
- The app **does not start, install or detect** `cloudflared` or `tailscale`. The settings page shows copyable steps per tunnel (with
  this page's port), links only the vendors' own docs, and `docs/guides/webhook-tunnels.md` holds the full guide.
- It **checks** from what Telegram reports: the address is validated before `setWebhook` (https, a public host name, an allowed port;
  `notifiers.CheckWebhookAddress`, mirrored in the page while typing) and `getWebhookInfo` is classified into stable codes
  (`notifiers.ClassifyWebhookProblem`). The page words each code in plain language (`constants/webhookProblems.ts`), with the raw text under "Details".
- Zero outbound probes and no polling: `getWebhookInfo` runs only when the person presses Verify (and registration already runs at startup).
- The tunnel exposes only `/api/v1/webhooks/`. `/admin` stays closed by the host allow-list (421 for an unlisted host); a header-based
  block on tunnel traffic was rejected, since headers are set by the tunnel and a plain proxy would not carry them.

## Consequences
- No process management, no secrets for a tunnel account held by the app, nothing to keep in step with the vendors' CLIs.
- Error wording depends on Telegram's message text (matched case-insensitively; unknown text becomes `other` and is shown raw).
- `/admin` closed by the host allow-list is pinned by `TestGuard_HostRuleOnlyAppliesToTheBrowserSurface` (guard.go covers only `/admin/`, so webhooks under any host pass).
- Not run over real HTTPS during the build: neither tool was installed; the live check is in the handoff.
