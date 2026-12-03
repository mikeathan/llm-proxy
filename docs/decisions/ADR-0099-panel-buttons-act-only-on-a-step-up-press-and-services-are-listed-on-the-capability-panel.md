---
id: ADR-0099
title: Panel buttons act only on a step-up press; a source's reads can come from its API description; services are listed on the capability panel
status: proposed
date: 2026-12-03
subsystems: [mcp, admin-ui]
supersedes:
superseded_by:
---

# ADR-0099: Panel buttons act only on a step-up press; reads from an API description; services on the capability panel

## Context
ADR-0097 kept panels read-only and parked buttons (P1). It let a panel read only tools that never ask (S1), so one read-only tool of a
mixed MCP server could not feed a panel without allowing the whole server. ADR-0098 left listing a source's reads from the service's own
API description as an alternative. On 2026-12-03 (PR #359) the owner asked for all three. The owner also asked that the MCP servers and HTTP
sources they add show up on the assistant's capability panel, with suggestions. Plan:
[panel-actions-and-service-discovery.md](../PLANS/cross-cutting/panel-actions-and-service-discovery.md).

## Decision
1. **Buttons (amends ADR-0097 P1).** A panel may carry up to 4 buttons. A button has a label (at most 30 characters) and one tool of an MCP
   server the stack offers now, with fixed arguments. Guides and source reads are not buttons. A button runs only when the owner presses it:
   - the screen first shows the exact tool and arguments;
   - then `POST /admin/api/panels/action` asks for the passphrase (step-up);
   - that press is the approval of that exact call, so a tool of an Ask server may be a button;
   - no schedule and no model tool can press it.
   Each button may be pressed once every 5 s. The answer is shown as at most 300 characters of plain text. Each press is kept in the agent
   watch record (`panel_action`). The panel is then read again.
2. **A per-tool panel switch (amends ADR-0097 S1).** A server set to Ask keeps `panel_tools`: tools that panels may read without asking.
   A chat still asks before each call. Saving the server is already step-up.
3. **Reads from an API description (takes up the ADR-0098 alternative).** `POST /admin/api/sources/discover` (step-up, because it uses
   the sealed key) fetches the description once, through the guard: at most 8 MiB, 20 s, and the typed path or 6 common paths. Only JSON
   is read. The route lists GET operations with no path value and no required query value, at most 300, each path checked by the same
   same-host rule as a saved read. Nothing is saved, and the model never sees it. The owner ticks reads into the form, then tests and saves
   as before.
4. **Services on the capability panel.** The Agents stack offers an optional `stacksdk.ServiceSource` port. The core bounds and cleans
   it (48 services, 24 parts) and shows a fifth area, "Your services": one line per MCP server and HTTP source, ready, needs you or off.
   Suggestions are sentences built in code around the owner's own names, never from a server's text. A line that needs fixing links to
   Agents · Tools.

## Consequences
- Panels now have a write path. It needs the passphrase every time, so a stolen session cookie alone cannot press a button.
- Which description path each named service publishes (Jellyfin, Immich, Pi-hole) is **not verified**. Pi-hole v6 may publish YAML only,
  and then the owner adds reads by hand.
- A per-tool switch trusts the owner to tick only tools that read. Its hint says so.

## Alternatives considered
- Buttons that run with no passphrase, approved once when saved: rejected, because a session cookie would then be enough to act.
- Letting the model press a button: rejected, because the press is the owner's approval of that call.
- Reading YAML descriptions: not done, because it needs a YAML parser dependency for one convenience.
- Building the services area from tool names in the core: rejected, because only the stack knows a server's status, trust and guide.
