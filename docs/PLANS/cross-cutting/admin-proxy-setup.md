---
status: partial
date: 2026-12-10
last_reviewed: 2026-12-10
related_specs: [SPEC-003, SPEC-009]
constitution_references: [I.4]
related_plans: [outside-the-lan-access.md, admin-api-authentication.md]
evidence: Built and tested 2026-12-10 (backend go test ./..., frontend npm test + build, e2e/auth.visual.spec.ts at 1440 and 390). Not run against a real Caddy, Tailscale or nginx.
---

# Guided TLS front end for the admin pages (Settings → Safety → Sign-in & access → Exposure → HTTPS setup help)

Decision: [ADR-0134](../../decisions/ADR-0134-the-app-detects-and-confirms-the-tls-front-end-for-the-admin-pages-and-does-not-run-it.md).

## Built
- `GET /admin/api/auth/exposure` also returns `connection` (peer, forwarded_proto, peer_trusted, host, host_listed, can_trust_peer), `trusted_proxies`, `allowed_hosts` (`handlers/exposure_proxy.go`).
- `POST .../exposure/trust-proxy`, `POST .../exposure/allowed-hosts`; both are step-up routes (`authenticate.go`); stores `AppContext.AddTrustedProxy` / `AddAllowedHost`.
- Trust accepts a private non-loopback peer when the body confirms that exact address (cloudflared on another machine, Docker bridge); the page shows "Is this the machine that runs your proxy?" and a firewall note instead of "bind to 127.0.0.1" for a remote proxy.
- Guides: Caddy (native, Docker), Cloudflare Tunnel + Access (native, Docker; Access first, separate webhook name, config.yml variant, ufw example), Tailscale Serve (Docker linked), nginx.
- Live stream keepalive (`pumpEvents`) for proxies with a read timeout.
- `SecureAccessGuide.vue` (a `ContextDrawer`, like the connector help drawers: proxy choice, then one numbered list of the proxy's steps, allow the name, trust, check), opened from the Exposure card (`ExposurePanel.vue`, which also offers "Review and trust" when the page came through a proxy that says https); hosted by `SignInSettings.vue` so a change that re-reads the card does not close it. `CodeStep.vue`, `constants/proxyGuides.ts`. The first version was an inline panel with a diagram; it was moved because a guide should not be part of the page.
- A service's operator names the front end without the UI (v0.208.0): `LLM_PROXY_ALLOWED_HOSTS` / `LLM_PROXY_TRUSTED_PROXIES` merge into the two lists at startup, add-only (`app.ApplyExposureEnv`, called from `boot.Startup`; names checked by `handlers.NormalizeHostName`, a webhook's name refused). `setup.sh` asks for both in the interactive install, writes them into the unit and saves them in `setup.conf` for `--unattended` (`prompt_exposure`, `clean_exposure_list`); `none` clears. The default proxy is `127.0.0.1,::1`: a tunnel that connects to `localhost` may arrive over IPv6. The 421 text names the installer, the IP-address route and the environment; the guide's "Installed as a service?" note says the same.
- The guides name no connector: the webhook-needs-its-own-name advice lives in the connector help (`WebhookPanel.vue` tunnel guide).

## Hand-over

Branch `claude/admin-proxy-setup`, pushed with its PR open (v0.206.0). Checks run: backend `go build`, `go test ./...`, complexity; frontend `npm test`, `npm run build`; `e2e/auth.visual.spec.ts` at 1440 and 390; the harness check. **Not run:** anything through a real Caddy, Tailscale, nginx or Cloudflare tunnel. First file to open: `frontend/src/constants/proxyGuides.ts`.

## Remaining Work
- [ ] Live check through the owner's real Cloudflare tunnel (cloudflared on another machine): Access login, then the app passphrase, then "Trust" with the confirmed address; leave the page open past 125 s and confirm the live stream survives; check the sign-in lockout counts the visitor's address (X-Forwarded-For) and not the cloudflared machine.
- [ ] Live check on a real install: Caddy in front on this machine (expect "Trust this proxy" offered, then `encrypted`), then Tailscale Serve (expect either the offer or the "did not say https" notice; the Tailscale pages do not document `X-Forwarded-Proto`), then nginx.
- [ ] Not stated by the vendor pages read: whether cloudflared passes `X-Forwarded-Proto` / `X-Forwarded-For` unchanged, whether SSE is supported through a tunnel, the Zero Trust Free user limit, the Tailscale-in-Docker image and serve JSON, `host.docker.internal`. The guides say so where it matters.
- [ ] Confirm the Tailscale command `tailscale serve --bg --https=443 http://127.0.0.1:<port>` (built from the CLI reference; no page shows that exact combination) and the nginx block.
- [ ] Decide whether `server.bind` gets a guarded write (loopback or trusted-proxy request only, with a restart note).
- [ ] Use `CodeStep.vue` in `WebhookPanel.vue`'s tunnel steps (same copyable block).
