---
status: partial
date: 2026-12-23
last_reviewed: 2026-12-23
related_specs: [SPEC-001, SPEC-003, SPEC-008]
constitution_references: [V.2]
related_plans: [widget-builds-any-model-handoff-2026-12-23]
evidence: Owner, 2026-12-23 - dashboards and cards redesign, and "inspect all the capabilities we have for further issues". ADR-0169, ADR-0170, ADR-0171; learnings mcp.md and agent-loop.md of the same day.
---

# Dashboard grid and tool audit (handoff)

**Status:** partial. Everything is built and tested; what is left needs the owner's service, phone and MCP server.

## State
- Branch `dashboard-grid-and-tool-refusals`, one pull request. No merge order.

## Remaining Work
1. After the deploy, ask again for "Make a dashboard panel with today's weather" on the model of `conv_20261223134018`. The fix was tested by replaying that chat's calls, not with the model.
2. Open the dashboard and the Assistant on a real phone: the checks used an emulated one.
3. Set `readOnlyHint: true` on nodeherder's reading tools, in its own repository (it sends `false` for all, a library default). Until then a failed read of it still stops the step (ADR-0171).

## First step
Item 1, then read the run in the journal: `journalctl -u llm-proxy.service`.
