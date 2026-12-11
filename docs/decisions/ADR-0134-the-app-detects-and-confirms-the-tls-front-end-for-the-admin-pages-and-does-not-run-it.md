---
id: ADR-0134
title: The app detects and confirms the TLS front end for the admin pages and does not run it
status: proposed
date: 2026-12-10
subsystems: [communication, platform]
supersedes:
superseded_by:
---

# ADR-0134: The app detects and confirms the TLS front end for the admin pages and does not run it

## Context
The Exposure card warns "this connection is not encrypted" on a network bind. The fix (a TLS proxy plus `server.trusted_proxies` and
`server.allowed_hosts`) was a hand-edited file. The owner asked for it to be UI-driven for Caddy, Tailscale and Cloudflare. ADR-0133
already decided the app does not start, install or detect `cloudflared` or `tailscale` for the webhook tunnel.

## Decision
- We will extend ADR-0133 to the admin pages: the app guides and checks, and does not install, start or configure a proxy.
- The page offers two writes, both behind the passphrase step-up (a script token never has it):
  - **Allow a name** (`POST /admin/api/auth/exposure/allowed-hosts`): adds one validated host name to `server.allowed_hosts`. It only adds
    (removing could lock the person out of the page that removed it). It refuses an IP, a port, a path, a wildcard, and the host of a
    registered webhook address (that name is a public tunnel; allowing it would put `/admin` on the internet, against ADR-0133).
  - **Trust this proxy** (`POST /admin/api/auth/exposure/trust-proxy`): stores the exact address the request itself came from, only when
    that is loopback or a private address (10/8, 172.16/12, 192.168/16, fc00::/7) and the last `X-Forwarded-Proto` is `https`. A proxy on another machine
    or a Docker bridge (a private, non-loopback peer) also needs the body `{"address": "<the peer>"}` to equal the peer, so the person saw which machine
    is trusted. A public address, a different address or a range is refused, so `0.0.0.0/0` is impossible by construction. (First version: loopback only;
    widened 2026-12-10 because a tunnel on another machine and a proxy in Docker both connect from a private address.)
- Guides for Caddy, Tailscale Serve and nginx live in `frontend/src/constants/proxyGuides.ts`: commands from the vendors' documentation, links to
  their own sites only, and a `caution` on anything the documentation does not show verbatim. Cloudflare Tunnel is offered for the admin pages
  only together with Cloudflare Access (a login in front), on its own hostname: Access is created before the route, and "Allow name" refuses the host of a
  registered webhook (ADR-0133 keeps the webhook name public and `/admin` off it). Caddy and Cloudflare also have a Docker way.
- `server.bind` is not written from the page: it needs a restart and cuts a remote browser off. The page tells the person to set it once
  `encrypted` is true.

## Consequences
- The proxy is the owner's; nothing here holds a vendor credential or runs a process.
- Tailscale's documentation does not say it sends `X-Forwarded-Proto`; the page reports "the proxy did not say https" when none arrives, which is the proof, not an assumption.
- A proxy on another machine means `server.bind` must stay on the network, so the page advises a firewall rule for that machine instead of "bind to 127.0.0.1".
- A public proxy address still needs a hand-written `trusted_proxies` entry.
- The live admin stream now writes a `: keepalive` comment at each 30 s credential check, so a proxy that closes a connection with nothing read (Cloudflare documents 125 s) does not end it.

## Alternatives considered
- **Manage Caddy/Tailscale/Cloudflare from the app** — process management, vendor credentials and per-vendor upkeep; see ADR-0133.
- **Let the person type a trusted proxy range** — a wrong range lets anyone forge `X-Forwarded-For` and walk around the sign-in lockout.

## Links
- Plan: [`admin-proxy-setup.md`](../PLANS/cross-cutting/admin-proxy-setup.md). Guide: [`service_setup.md`](../service_setup.md#encrypted-access-a-tls-front-end).
