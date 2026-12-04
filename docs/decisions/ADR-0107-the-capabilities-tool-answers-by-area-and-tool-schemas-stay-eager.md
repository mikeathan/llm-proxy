---
id: ADR-0107
title: The capabilities tool answers by area, and tool schemas stay eager
status: proposed
date: 2026-12-04
subsystems: [mcp, agent-loop]
supersedes:
superseded_by:
---

# ADR-0107: The capabilities tool answers by area, and tool schemas stay eager

## Context
The owner asked for the capability inventory (what the assistant can do, the owner's services included) without spending prompt space on it, and
suggested a tool that fetches grouped tools on demand instead of listing every tool in the prompt. The `capabilities` tool already existed but gave
one flat line per core tool, with no groups and none of the owner's services; the grouped view (`capabilities.BuildPanel`) served only the screen
and `/can`. Measured 2026-12-04 (throwaway test over the real manifests): the 30 core tools are 22,501 characters of schema, the 8K-window mode
already offers 15 of them (8,717 characters), and the system prompt is 3,650. The first request of an 8K window sits 5 characters under its limit
(`TestFirstChatRequest_FitsAnEightKWindow`): a longer tool description failed it twice while building this.

## Decision
`capabilities` answers by area, from the panel the screen shows (`LocalToolRegistry.Areas`, set in `app/capability_panel.go capabilityAreasOf`).
With no argument it returns a short overview, one line for each area: id, title, how many lines are ready, need the owner or are off, and no item
text, so it does not grow with the owner's setup. `area=<id>` returns that area's lines (the owner's services are the area `services`, the
drafts the assistant can make are `build`), and what the lines leave out but the model must use: the granted folders with `files` (the file tools take a full path in one) and the scan
profiles with `network` (`network_scan` takes a profile's name as its mode); a test wires all three hooks. `area=tools` is the old flat list with scan profiles and granted folders, and it is the answer when
the panel cannot be built. The panel is cut to the tools this chat is shown (`ShownToolsFrom`), so an agent profile's or a small window's limits
show as not available. A connector reply is brief, as `/can` is. The tool's description stays static (the tool list is sent every step).

We will not send only a "find tools" tool and load schemas by group on demand. Schemas are the part that costs, but loading them mid-run changes
the tool list, so a provider's prompt cache breaks at each load; each group is an extra round trip on a local model; and a small local model
that is not shown a tool cannot be relied on to ask for it. The small-window mode already trims what an 8K window gets. If a measurement on
vertex shows the tool list is the pressure on a larger window, plan a per-profile tool set first (an agent profile already hides tools).

## Amendment 2026-12-04 (measured on vertex)
Qwen3.6 served at 16,384: a bare "hi" is a 10,004-token first request (61%), about 8.8k of it tool schemas; a 6-step run reached ~14.6k a step and finished. Per-profile tool sets were weighed
and not built: a tool outside the profile cannot be reached, so a question that needs it gets an "I can't"; the default for General would decide it for every chat; the sets do not shrink MCP or
source tools, which grow with the owner's setup. Decision: leave the tool list as it is. Reopen when a run on vertex hits the context limit (the first request measured again, same method:
`run.prompt_tokens` on the user message in the session history). docs/learnings/mcp.md 2026-12-04.

## Consequences
- "What can you do?" costs the capabilities schema (430 characters) and a short answer; the inventory is read only when asked.
- The description of `capabilities` was shortened to stay inside the 8K budget; the bound test is the guard.
- A new area is a row in the panel table and shows up in the overview with no other change.

## Alternatives considered
- **The inventory in the base prompt** — costs every chat, and the 8K window has no room.
- **A tool-search tool that loads schemas on demand** — above; deferred, not rejected for a window that needs it.
- **One answer with every area in full** — the services area alone grows with the owner's sources and servers.

## Links
SPEC-003 2.109; `backend/internal/core/capabilities/overview.go`; ADR-0099, ADR-0101; `docs/learnings/mcp.md` 2026-12-04.
