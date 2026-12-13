---
status: partial
date: 2026-12-12
last_reviewed: 2026-12-12
related_specs: [SPEC-003, SPEC-008]
related_plans: [feature-builder-discoverability.md, panel-actions-and-service-discovery.md]
evidence: Owner request 2026-12-12 ("improve the capabilities area both UI and backend ... more capabilities for user friendly layout and suggestions"); ADR-0101 constraints read; checks listed below run the same day.
---

# Capabilities area: improvements

The panel (`core/capabilities`, `CapabilitySheet.vue`, the home row) is built (ADR-0101). This pass takes what a reading of the code and the ADR found.

## Constraints kept
The panel grants nothing (fixes are links); a hint that names a tool appears only while that tool is shown; owner-data notes are never sent and `asked` stays counts; the model's `capabilities` tool output and schema are untouched (they cost tokens every turn, ADR-0135); the `/can` connector reply is unchanged; the home opens minimal and fits 1280x720, so new lines go in the **sheet**; the desktop sheet stays under 420px; no new store and no polling.

## Built
| # | What | Where |
|---|------|-------|
| A | Find also matches an area's name and summary and then shows all its lines ("network" finds Network) | `CapabilitySheet.vue` |
| B | A quiet "N need you · Show" line lists the lines that wait on the owner with their fix links; the header counts what is off | `CapabilityNeeds.vue`, `CapabilitySheet.vue` |
| C | An asked-for line links to where its tool is turned on (`asked[].fix_to`); text stays shaped by `askedLine` | `capabilities/panel.go`, sheet |
| D | Two sentences each for Search the web, Read a page and Recall, written by code | `capabilities/hints.go`, `panel.go` |

## Measured, not changed
`BuildPanel` takes about 6.5 microseconds and 50 allocations on the full tool set (`BenchmarkBuildPanel`). The reads the handler makes (state, inventory, services) were not timed on a real workspace here, so nothing was optimised.

## Dropped, with the reason
- Ranking never-tried lines first: no per-tool usage count exists in the repo (searched), and a new store is outside ADR-0101.
- A wider desktop sheet: the visual spec asserts under 420px.
- A needs-you strip on the home: the home's fit has broken three times.
- Linking "asked" entries to Feature Builder: a refusal has no sentence to hand it.

## Left for the owner
Look at the sheet on a phone and a desktop with real data (the visual baselines use fixtures); Feature Builder checks 19 to 22 from the Tier A handoff are unchanged.

## Remaining Work
Built; the owner looks at it with real data, then the plan is archived.
