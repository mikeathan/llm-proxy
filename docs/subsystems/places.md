---
subsystem: places
specs: [SPEC-017]
---

# Places

What is around the owner, on a map and in a chat: position, places of OpenStreetMap, the *Around me* board, `places_nearby`.

Start here, then open only what the task needs.

| | |
|---|---|
| **Contract (current behavior)** | [SPEC-017](../SPECS/places.md) |
| **Code** | `stacks/places/` (`tiles.go` map tiles, `mvt.go` their reader, `kinds.go` kinds of place, `find.go`, `names.go` name search, `memory.go` position and results, `store.go`, `tool.go`), `backend/internal/app/places_tools.go`, `backend/internal/app/stacks.go` (`placesPolicy`), `frontend/src/components/places/`, `frontend/src/composables/places/`, `frontend/src/utils/places/` |
| **Architecture** | [map](../architecture/map.md) · [contracts](../architecture/contracts.md) · [checklists](../architecture/checklists.md) · [pitfalls](../architecture/pitfalls.md) — search pitfalls for: stack |
| **Decisions (why)** | [ADR-0178](../decisions/ADR-0178-around-me-is-a-places-stack-with-a-vector-map-drawn-here-and-read-here.md) A Places stack with a vector map that is drawn and read here |
| **Open plans (next)** | [`cross-cutting/weather-panel-and-around-me-handoff-2026-12-23.md`](../PLANS/cross-cutting/weather-panel-and-around-me-handoff-2026-12-23.md) (partial: built, not committed; left: merge, deploy, switch on) |
| **Learnings (tried before)** | [`learnings/places.md`](../learnings/places.md) — read before proposing an approach |
| **Evidence (audits, evals)** | _none yet_ |
| **Skills** | — |
| **Guides** | — |
| **Archived plans** | — |
