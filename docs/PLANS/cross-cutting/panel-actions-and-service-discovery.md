---
status: partial
date: 2026-12-03
last_reviewed: 2026-12-03
related_specs: [SPEC-008, SPEC-003, SPEC-006]
constitution_references: [I.5, V.2, V.3]
related_plans: [sources-and-panels.md, services-and-panel-fixes.md, feature-builder-tier-a-design.md]
evidence: Read 2026-12-03 - stacks/agents (tools.go readable/panelProblem/stackCaller, panels/panels.go, panels_routes.go, sources/sources.go Reader, mcpclient/server.go Trust, pool.go Tools), stacks/sdk DynamicTool and RouteSpec AccessStepUp, backend core/capabilities panel.go and app/capability_panel.go, core/toolregistry/dynamic.go StackTools, frontend CapabilityItems.vue, PanelCard.vue, SourceForm.vue.
---

# Panel buttons, reads from an API description, a per-tool panel switch, and services on the capability panel

**Status:** active. On 2026-12-03 the owner asked for all three follow-ups in PR #359: "Buttons on panels that act", "Filling a source's reads from
the service's OpenAPI description" and "A per-tool switch that lets one tool from an Ask-trust MCP server feed a panel". They also asked: "it will be good if
the system can identify their capabilities and get added in the assistant panel, so the user can see what is there and give it some
suggestion". The details below are this plan's choices (flagged), within ADR-0097 and ADR-0098.

## Decisions (agent's choices, flagged for the owner's review in the PR)

| # | Question | Choice |
|---|---|---|
| B1 | What a button calls | One tool of an MCP server the stack offers now, with arguments fixed when the panel is saved. Guides and HTTP source reads are not buttons, because a read never changes anything |
| B2 | May a button call a tool of an Ask server? | **Yes.** Pressing a button is a step-up route (passphrase, Constitution I.5), and that press is the owner's approval of that exact call. A saved button never runs without a press: there is no schedule and no model tool that presses it |
| B3 | Bounds | At most 4 buttons a panel. A label is at most 30 characters. One press per button every 5 s. The answer shown is at most 300 characters of plain text. After a press, the panel is read afresh |
| B4 | Drafting | `propose_panel` may carry `actions`. The draft card lists each button with its exact tool and arguments, so the owner sees what Add approves |
| T1 | The per-tool switch | An MCP server set to Ask keeps `panel_tools`, the server's tool names that panels may read without asking. A chat still asks before each call. Saving the server is already step-up |
| O1 | Where the description is found | An optional path typed by the owner. Otherwise these common paths are tried in order, at most 6 tries: `/openapi.json`, `/swagger.json`, `/api-docs/openapi.json`, `/api/openapi.json`, `/v3/api-docs`, `/swagger/v1/swagger.json`. Only JSON is read, not YAML. Which path each named service uses is **not verified** |
| O2 | What is offered | The GET operations whose path has no `{...}` part, each with its summary. A path that needs a value is counted, not offered. At most 300 are listed. The read's path is the server prefix (`servers[0].url` or Swagger `basePath`) joined to the operation path, checked by the same `joinPath` rule |
| O3 | Access and bounds | A step-up route, because it uses the sealed key, like Test. One fetch of at most 8 MiB in at most 20 s, through the guard. Nothing is saved: the owner picks reads into the form, then tests and saves as before. The model never sees it |
| C1 | Services on the capability panel | A fifth area, "Your services". It has one line per MCP server and per HTTP source, each with a status: ready, needs you (failing, or Ask, said plainly), or off. A ready line lists its tools or reads as detail, and its suggestions are sentences built in code from the owner's own names, never from a server's text. A line that needs fixing links to Agents · Tools |
| C2 | How the core learns the services | An optional `stacksdk.ServiceSource` port that the Agents stack implements from its settings and the pool's view. The core bounds and cleans what it gets (`StackTools.Services`), as it does for tools |

## Slices

1. **Per-tool switch** (T1): `mcpclient.Server.PanelTools` (Validate bounds) and its core mirror (`models.MCPServerSetting`, round-trip test). Then `Pool.PanelReadable`, and `readable` reworked onto it. `panelProblem` says "Allow the server, or let panels read this tool". Test: `cd stacks/agents && GOWORK=off go test ./...`.
2. **Buttons** (B1 to B4): `panels.Action` with Validate; `PanelSetting.Actions` in the mirror; `POST /admin/api/panels/action` (step-up) with a per-button floor; the view drops its kept copy after a press; `propose_panel` schema and card data.
3. **API description** (O1 to O3): `sources.Discover` (pure parser plus a fetch through the reader's client) and `POST /admin/api/agents/sources/discover` (step-up).
4. **Services port** (C1, C2): `stacksdk.ServiceSource` with `Service` and its bounds; the Agents stack implements it; `StackTools.Services`; `capabilities.Facts.Services` builds the area; `FixToAgentTools`.
5. **Screens:** buttons on PanelCard (confirm, then passphrase, then the answer line) and on PanelDraftCard; the per-tool switch on McpServerForm; "Find reads" on SourceForm; the services area and its suggestion chips in CapabilityItems.
6. **Docs:** an ADR (amends ADR-0097 P1 and S1, and ADR-0098 alternatives); SPEC-008, SPEC-003; Constitution I.5 step-up list; hub capability rows; learnings; VERSION 0.159.0.

**Owner review (2026-12-03, after #360):** B2 accepted ("b2 yes"); O1 accepted as recommended, with YAML read too
([feature-builder-discoverability.md](feature-builder-discoverability.md), ADR-0099 amendment).

## Remaining Work

All six slices are built on branch `feature-builder-close-out` (PR #359, v0.159.0). Left, all on the owner:
1. Review decisions B2 (a button may call an Ask server's tool, because the press is step-up) and O1 (the common description paths are not
   verified per service) in the PR, then merge.
2. The vertex checks 11 to 15 in the [handoff](feature-builder-tier-a-handoff-2026-12-02.md).
3. After them, harvest into ADR-0099 and archive this plan.
