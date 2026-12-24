---
subsystem: tool-registry
specs: []
---

# Tool catalog and registry

The one tool catalog, manifests, registration and tool implementations, including web search.

Start here, then open only what the task needs.

| | |
|---|---|
| **Contract (current behavior)** | _no SPEC yet_ — the open plan below is the governing document |
| **Code** | `backend/models/tools.go`, `backend/internal/core/toolregistry/`, `backend/internal/core/tools/` |
| **Architecture** | [map](../architecture/map.md) · [contracts](../architecture/contracts.md) · [checklists](../architecture/checklists.md) · [pitfalls](../architecture/pitfalls.md) — search pitfalls for: tool, manifest, category, registry |
| **Decisions (why)** | [ADR-0180](../decisions/ADR-0180-more-of-the-map-from-free-open-sources-kept-on-this-computer.md) More of the map from free, open sources, kept on this computer · [ADR-0177](../decisions/ADR-0177-a-draft-that-says-what-it-wants-makes-a-card-and-a-run-never-ends-on-a-card-that-is-not-there.md) A draft that says what it wants makes a card, and no run ends on a card that is not there · [ADR-0178](../decisions/ADR-0178-around-me-is-a-places-stack-with-a-vector-map-drawn-here-and-read-here.md) Around me is a Places stack with a vector map · [ADR-0118](../decisions/ADR-0118-a-dashboard-panel-may-read-the-weather-through-the-weather-port-and-a-refusal-names-what-a-panel-can-read.md) A panel may read the weather through the Weather port; a refusal names what a panel can read (accepted 2026-12-05)<br>[ADR-0116](../decisions/ADR-0116-the-weather-card-and-the-weather-tool-read-one-shaped-reading-and-the-phone-summary-carries-one-weather-line-without-the-place.md) Weather card, tool and phone line read one reading (proposed) |
| **Open plans (next)** | [`cross-cutting/search-tool-calling.md`](../PLANS/cross-cutting/search-tool-calling.md) |
| **Learnings (tried before)** | [`learnings/tool-registry.md`](../learnings/tool-registry.md) — read before proposing an approach |
| **Evidence (audits, evals)** | _none yet_ |
| **Skills** | [`engineering-practices`](../../.agents/skills/engineering-practices/SKILL.md) |
| **Guides** | — |
| **Archived plans** | others by topic in [`ARCHIVE/README.md`](../PLANS/ARCHIVE/README.md) |
