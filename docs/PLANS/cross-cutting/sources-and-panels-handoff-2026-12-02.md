---
status: partial
date: 2026-12-02
last_reviewed: 2026-12-02
related_specs: [SPEC-008, SPEC-003, SPEC-006]
related_plans: [sources-and-panels.md]
---

# Sources and panels: handoff (owner checks left)

**Branch:** `sources-panels-mcp-guide` from origin/main dc442692, v0.157.0, PR #357 (pushed, not merged). Plan and owner
decisions P1-P7: [sources-and-panels.md](sources-and-panels.md). Decision: ADR-0097. Contracts: SPEC-008 2.1, SPEC-003 2.101, Constitution I.5.

## Built

1. **MCP guide**: `stacks/agents/mcpclient/guide.go`: text resources offered as `mcp_guide__<server>` (no ask); each tool points at it.
2. **HTTP sources**: `stacks/agents/sources`, `pick`, `sources_routes.go`; tool `source__<name>`; Agents · Tools section.
3. **Panels**: `stacks/agents/panels`, `panels_routes.go`, `propose_panel`; dashboard cards `panel-<id>`; chat `panel_draft` card
   (Preview, Add to Home); Agents · Tools list (Put on Home, Remove).
4. **Core**: settings mirror (`models.AgentsConfig`), module switches `http_sources`/`panels` and the `panels` layer, generic
   `tool_card` event (`offerCard`, attended web chats only).

## Checks run (2026-12-02)

`go build ./...`, `go test ./...` (backend), `go run ./tools/check-complexity/`, `GOWORK=off go test ./...` in `stacks/agents` and
`stacks/sdk`, `npm test`, `npm run build`, `./scripts/check-agent-harness.sh`. Visual specs: see the PR body for which ran and their result.
**Not run:** anything against vertex; no end-to-end chat with a real model proposing a panel.

## Left, in order (owner)

0. **Decide:** may a panel read the tools of an MCP server set to Ask (marked on the card), or only Allow servers and sources (built now)?
   If Nodeherder is on Ask on vertex, the TV panel needs it set to Allow under Agents, Tools first.

1. Merge, deploy to vertex, then on vertex: Agents · Modules shows HTTP sources and Panels on.
2. Ask the assistant a Nodeherder metric question ("how much energy did the TV use today?"): it should read `mcp_guide__nodeherder` first.
3. Ask for a panel ("a panel with the TV power and today's energy"): a draft card shows; Preview (passphrase) shows values; Add puts it on Home.
4. Add one HTTP source (for example the Pi-hole summary) with Test; ask the assistant about it.

## Traps

- `stacks/agents` is not in go.work: `cd stacks/agents && GOWORK=off go test ./...`.
- Only `mcp__` names fail closed in `StackTools.Policy`; the new tools never ask. Keep any tool that asks under `mcp__`.
- A local model on a window under 16k tokens is not offered MCP, source or panel tools (`toolpolicy.KeptOnSmallWindow`, learnings/mcp.md).
- Lock down: the Agents stack's dial refuses while it is on (`refuseWhileLockedDown`, backend/internal/app/stacks.go); MCP connections fail while
  it is on. Not checked: that the MCP servers reconnect by themselves once lock down is lifted (check on vertex).
- `reconcile` keeps `panel-*` cards without a definition on purpose: dropping them would save them away on the next edit.

**First thing to open:** the PR, then this list.
