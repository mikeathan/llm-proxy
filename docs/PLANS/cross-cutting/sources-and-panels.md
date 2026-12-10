---
status: partial
date: 2026-12-02
last_reviewed: 2026-12-03
related_specs: [SPEC-008, SPEC-003, SPEC-006]
constitution_references: [I.1, I.2, I.5, III.6, IV.6, V.2, V.3]
related_plans: [feature-builder-plugins.md, feature-builder-tier-a-design.md, mcp-in-agents-stack.md]
evidence: Read 2026-12-02 - stacks/agents (mcp.go, mcpclient conn/pool), stacks/sdk ports (HTTP, Vault, ToolSource, DynamicTool, ToolResult), core/dashboard validate, frontend cardRegistry, assistant agent_events offerDraft. Live: nodeherder MCP at http://192.168.50.241/api/mcp answers initialize (2025-06-18), offers one tool (query_device) and one resource (nodeherder://system-prompt, 6 KB, the device and metric list the tool says to read first); vertex lists it ready.
---

# Sources and panels: connect what you run, ask it, and get a panel for it

**Status:** partial: built and merged (#357); archive after the owner checks. Owner asked 2026-12-02: "build layer 1 and 2 and fix this thing with the mcp you found. all in one pr".
This replaces "Tier D first" as the next step of [feature-builder-plugins.md](feature-builder-plugins.md): no model-written code runs; a
source and a panel are data the owner saves with the passphrase.

## Owner decisions (2026-12-02, each as recommended)

| # | Decision | Answer |
|---|---|---|
| P1 | Buttons that act on a panel | **Later**, as their own change. v1 panels only read |
| P2 | Where panel data comes from | **MCP tools and HTTP sources** (the Agents stack's own tools). Network and radio keep their own cards; no stack-to-stack call. **Amended 2026-12-05 (ADR-0118): weather alone is also readable, through the Weather port.** |
| P3 | Reading an MCP server's guide (its text resources) | **No ask**: a resource read cannot change anything by protocol; cached at connect; shown to the model as the server's own untrusted words (V.2) |
| P4 | Pieces | number, table, list, line chart, status, text |
| P5 | Source keys | in a header only (bearer or a named header), sealed by the vault like MCP sign-ins; a key in the address is refused (learnings/platform 2026-11-28: a URL error prints the key) |
| P6 | Refresh | at least 30 s, only while the card is on screen, one shared server-side fetch per panel |
| P7 | Saving a source or a panel | passphrase (step-up): a saved panel pre-approves fixed calls to tools that would otherwise ask (G2 widening) |

## Slices (one PR)

1. **MCP guide.** The client lists and reads a server's text resources at connect and on `resources/list_changed` (bounded), and offers one
   read-only tool per server, `<server>__guide`, that returns them labelled as the server's own text. Tools of that server mention it.
2. **HTTP sources** (Agents stack, Tools layer, new module). Name, GET address (http or https; LAN through the guard), sign-in (none, bearer,
   header), the fields to keep (a closed path grammar: dots, `[n]`, `[*]`), a line saying what it answers. Each source is one tool with no
   arguments, `source_<name>`. Routes: list, add, change, remove, test (writes and test are step-up).
3. **Panels** (Agents stack, new module). A panel is a title, a refresh period and up to 8 pieces; each piece names one tool of the stack
   and fixed arguments, and what to pick from the answer. Routes: list, data (one shared fetch per period), add, change, remove, preview
   (step-up). The model proposes one with `propose_panel`; the chat shows a card (generic stack tool card) with Preview and Add.
4. **Screens.** Agents page: Sources and Panels beside MCP servers. Dashboard: a panel is a card (`panel-<id>`), drawn by one generic renderer
   (text only, no HTML from data). Chat: the panel draft card.
5. **Docs.** ADR, SPEC-008 and SPEC-003 entries, Constitution I.5 step-up list, capability rows, learnings, version.

## Remaining Work

All five slices are built on branch `sources-panels-mcp-guide` (v0.157.0; ADR-0097, SPEC-008 2.1, SPEC-003 2.101). Merged as #357. The owner's
vertex check (2026-12-02) passed the guide and found the issues that [services-and-panel-fixes.md](services-and-panel-fixes.md) fixes (v0.158.0).
Harvest and archive this plan together with that one. Carried from the panel-reads-core-weather handoff (merged in #378, v0.174.0; harvested 2026-12-09): on vertex, ask the assistant for "a dashboard panel with today's weather", add the card, and confirm it shows the saved place's hours, survives a restart and never names the place. Found in the same chat and not fixed (`docs/learnings/mcp.md`): `check_setup {"kind":"source"}` with no name errors instead of listing; the stuck detector treats a "Not executed" call as a repeat; `check_setup` does not list the weather.
