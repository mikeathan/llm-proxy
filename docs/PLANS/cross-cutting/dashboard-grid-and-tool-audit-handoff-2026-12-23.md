---
status: partial
date: 2026-12-23
last_reviewed: 2026-12-23
related_specs: [SPEC-001, SPEC-003, SPEC-008]
constitution_references: [V.2]
related_plans: [widget-builds-any-model-handoff-2026-12-23]
evidence: Owner, 2026-12-23 - dashboards and cards redesign, and "inspect all the capabilities we have for further issues". ADR-0169, ADR-0170; learnings mcp.md and agent-loop.md of the same day.
---

# Dashboard grid and tool audit (handoff)

**Status:** partial. Everything is built and tested; what is left needs the owner's service and phone.

## State
- Branch `dashboard-grid-and-tool-refusals`, one pull request. No merge order.

## Remaining Work
1. After the deploy, ask again for "Make a dashboard panel with today's weather" on the model of `conv_20261223134018`. The fix was tested by replaying that chat's calls, not with the model.
2. Open the dashboard and the Assistant on a real phone: the checks used an emulated one.
3. Owner's decisions: may a server's own read-only mark let the other reads of a batch go on after one fails, and may a one-item list be read as its one text (`docs/learnings/mcp.md`, 2026-12-23, "not changed")?

## First step
Item 1, then read the run in the journal: `journalctl -u llm-proxy.service`.
