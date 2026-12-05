---
id: ADR-0113
title: A source reads through one shared client, a card keeps its last good reading, and an MCP server can pin a certificate
status: proposed
date: 2026-12-05
subsystems: [mcp, admin-ui]
supersedes:
superseded_by:
---

# ADR-0113: A source reads through one shared client, a card keeps its last good reading, and an MCP server can pin a certificate

## Context
ADR-0112 closed each read's connection, which fixed the leak but paid a TLS handshake per read of an https source. A card whose service blinked showed red until the next refresh. A read that worked and then got a 404 gave the owner no hint that the service had renamed its paths. MCP servers could not use the certificate pin of ADR-0111 or Basic sign-in.

## Decision
- **Shared client.** `sources.Reader` keeps one HTTP client per trust (the SHA-256 pin, or none), made on first use through the core's guarded port. Every source with the same trust shares it and its connections. A client unused for 2 minutes is closed and dropped; `Forget` drops clients no listed source needs; `Close` (on stack stop) ends all. The retry of ADR-0112 closes the shared client's idle connections first, so it gets a fresh one. The key is the pin alone because the sign-in travels in each request's headers.
- **Last good reading.** A transient source failure (unreachable, timeout, 5xx; `panels.TransientError`) keeps a piece's previous reading with `kept_at`, and the card says "Last good reading, N min ago". A refusal (401, 404, a bad path) still shows red, so a real fault is not hidden.
- **Moved.** A 404 on a read whose last good answer came from the same cache key is the outcome `moved`. The source list names those reads, and the source page opens Find reads again beside a notice.
- **Usual panel.** A fixed list in the repo (`stacks/agents/templates.go`) offers a panel only when the source already has the read and the value. Shipped: Jellyfin films (`/Items/Counts`, `MovieCount`) and Portainer containers (`/api/endpoints/<id>/docker/containers/json`, `[*].Id`, from docs.portainer.io/api/examples; the read path is matched by pattern). Pi-hole is not shipped: its value names are not recorded in the repo.
- **MCP.** `cert_pem` on an MCP server (https only, not with a CA file), pinned the same way as a source; a failed handshake offers the certificate the service presented. `certpin` is a package of its own, shared by sources and MCP. The MCP form gets Basic sign-in.

## Consequences
- One connection pool per trust; a pinned and an unpinned source never share. A reload of settings does not cut a read in flight.
- A transient failure is never shown as red for the first refresh; a service down for a long time shows its last reading with a growing age, not an empty card.
- A template that is wrong for a service is a one-line edit in `templates.go`; a new one needs its value names sourced first.
- Unverified on vertex: the shared client against a real https service, Basic and the pin on a real MCP server.
