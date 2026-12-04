---
id: ADR-0112
title: A source read drops its connection, tries once more after a blip, and a source can sign in with a user and password
status: proposed
date: 2026-12-04
subsystems: [mcp, admin-ui]
supersedes:
superseded_by:
---

# ADR-0112: A source read drops its connection, tries once more after a blip, and a source can sign in with a user and password

## Context
A sweep of the Feature Builder's source path (2026-12-04) found three things:
- `stackport.HTTP.Client` builds a new transport per call ("each connection of a stack makes its own"), and a source read made one per read and never
  closed it. Each read left a keep-alive socket and two goroutines for the 90 s idle timeout, so a dashboard of panels refreshing many reads held dozens.
- A home server that is restarting or briefly overloaded turned a panel card red for one refresh and logged a failed read.
- Sources signed in by bearer token or one named header only. Many LAN services (routers, NAS boxes, Pi-hole v5, qBittorrent behind a proxy) use HTTP Basic.

## Decision
- **Drop the idle connection.** `Reader.send` closes its client's idle connections when the read ends. A per-read client can never reuse them. (A shared,
  keyed client pool would also save the TLS handshakes; it is not built because nothing measured them.)
- **One more try after a blip, for reads.** `Reader.get` tries again once, after 400 ms, when the first try met a dropped or refused connection or a 502, 503 or
  504. Any other answer is final: 401, 403, 404, 429 and 500 are answers, and a wrong key must not be sent twice. The pause and the second try share the
  read's 15 s limit. Discovery and test-of-an-address probes are not retried.
- **Basic sign-in.** `auth_kind: basic`. The owner types `user:password` in the one key field and it is sealed whole, like every key; the stack sends
  `Authorization: Basic <base64>`. The first colon splits user from password; a value with no user or no colon is refused before any request, as for the
  other kinds. The MCP server form does not offer it (the client accepts it). A value that could never sign in is refused where it is typed (`sealFor`, so at save and at test, and in the form), never sealed to fail at every read.

## Consequences
- No new egress and no new secret store: the dial still goes through the guard and the value is sealed as before.
- A read of a dead host fails 0.4 s later than before.
- Changing the retry set or adding a pool is a change to this ADR.
