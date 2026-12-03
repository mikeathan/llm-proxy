---
id: ADR-0104
title: The terminal does not name the owner's saved services; their own tools reach them
status: proposed
date: 2026-12-03
subsystems: [guardrails, mcp]
supersedes:
superseded_by:
---

# ADR-0104: The terminal does not name the owner's saved services; their own tools reach them

## Context
On vertex (conv_20261203161436, 2026-12-03) a model that could not get the list it wanted from the Jellyfin source went around it: curl
from the terminal to the source's host, with no sign-in, then a POST to `/Users/AuthenticateByName` with `admin` and an empty password.
The source tool's words already said "never reach this address another way"; nothing enforced it. Options weighed with the owner: (A) refuse
a terminal command that names a saved service's host; (B) deny those hosts at the egress proxy (off by default, and only programs that use
`HTTP_PROXY` go through it); (C) no terminal network in chat unless the owner turns it on; (D) words only.

## Decision
We will take A. The SDK's `Service` carries the host each saved HTTP source and MCP server is reached at (no scheme, port or path), the core
cleans it, and the guardrail engine refuses a terminal command that names one as a whole host (`ErrServiceHost`), pointing at the service's
own tool (`source__<name>`, which sends the owner's sign-in) or its server's tools. It is checked after the terminal's own rules, at every
call, and an approval of that exact call lets it through, as for every terminal refusal. Hosts on this computer (`localhost`, loopback) are
not guarded.

## Consequences
- The vertex detour (curl and the login attempt to the source's host) is refused, with a next step that keeps to the owner's reads.
- A command that spells the host another way (a variable, another name for it, a DNS alias) is not caught; this is a guard on the words, like
  the path guard, not on the connection. B or C would be needed for that.
- A command that only mentions the host (`echo`, `grep` of a log) is refused too; the owner can approve it.
- A local service on loopback is not guarded.

## Alternatives considered
- **B, the egress proxy.** Off by default; programs that open their own connections skip it.
- **C, no network.** Breaks `pip install` and every web use of the terminal until the owner turns it on.
- **D, words only.** Already tried; the model ignored them.

## Links
- `docs/learnings/mcp.md` (2026-12-03), ADR-0102, SPEC-006 1.13, SPEC-008 2.6, `backend/internal/core/assistant/guardrails/servicehosts.go`.
