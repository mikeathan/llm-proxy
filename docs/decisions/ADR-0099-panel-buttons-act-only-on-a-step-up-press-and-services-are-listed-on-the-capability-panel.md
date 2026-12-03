---
id: ADR-0099
title: Panel buttons act only on a step-up press; a source's reads can come from its API description; services are listed on the capability panel
status: accepted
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
   the sealed key) fetches the description once, through the guard: at most 8 MiB, 20 s, and the typed path or the common paths. JSON and
   (since the amendment below) YAML are read. The route lists GET operations with no path value and no required query value, at most 300, each path checked by the same
   same-host rule as a saved read. Nothing is saved, and the model never sees it. The owner ticks reads into the form, then tests and saves
   as before.
4. **Services on the capability panel.** The Agents stack offers an optional `stacksdk.ServiceSource` port. The core bounds and cleans
   it (48 services, 24 parts) and shows a fifth area, "Your services": one line per MCP server and HTTP source, ready, needs you or off.
   Suggestions are sentences built in code around the owner's own names, never from a server's text. A line that needs fixing links to
   Agents · Tools.

## Consequences
- Panels now have a write path. It needs the passphrase every time, so a stolen session cookie alone cannot press a button.
- Which description path each named service publishes (Jellyfin, Immich, Pi-hole) is **not verified**. Pi-hole v6 may publish YAML only;
  the amendment below reads YAML too.
- A per-tool switch trusts the owner to tick only tools that read. Its hint says so.

## Alternatives considered
- Buttons that run with no passphrase, approved once when saved: rejected, because a session cookie would then be enough to act.
- Letting the model press a button: rejected, because the press is the owner's approval of that call.
- Reading YAML descriptions: first left out, because it seemed to need a YAML parser dependency. Taken up in the amendment below:
  `gopkg.in/yaml.v3` was already in the module graph.
- Building the services area from tool names in the core: rejected, because only the stack knows a server's status, trust and guide.

## Amendment (2026-12-03, v0.161.0)
The owner accepted B2 ("b2 yes": a button may call a tool of an Ask server, because the press is step-up) and O1 ("use your
recommendations") after #360. Plan: [feature-builder-discoverability.md](../PLANS/cross-cutting/feature-builder-discoverability.md).
1. **YAML descriptions (O1).** A description that is not JSON but looks like OpenAPI or Swagger is read with `gopkg.in/yaml.v3`. It was
   already a direct dependency of `backend/` and an indirect one of `stacks/agents`, so it is promoted to direct with no new download. A
   YAML description is held to 2 MiB rather than 8, because yaml.v3 builds a whole node tree: `BenchmarkParseSpec_YAML` measured 2 MiB at
   319 ms and 58 MB allocated on an Apple M4. The common paths add `/openapi.yaml` and `/swagger.yaml` after the six JSON ones (8 tries,
   inside the same 20 s). The `spec` structs carry `yaml` tags, because yaml.v3 does not read `json` tags.
2. **Values typed at the press (amends decision 1).** A button may name up to 2 `inputs` (name, label, `text` or `number`). The
   assistant drafts which values a button asks for, never the values. Each input must be a property of the tool's input schema, of a
   matching type and not also a fixed argument; this is checked when the panel is saved and again at every press. At the press
   (`{id, action, values}`) every input needs a value, no other value is taken, a text is one line of at most 200 characters, and a
   number is whole when the schema takes only an integer. A refused value answers 400 before the 5 s floor is counted. The confirmation
   shows the final call with the values. The agent record keeps the tool and panel, never a value.
