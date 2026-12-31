---
subsystem: places
specs: [SPEC-017]
---

# Places

What is around the owner, on a map and in a chat: position, places of OpenStreetMap, the *Around me* board, map views and saved areas, the way to a place, `places_nearby`, `place_details`.

Start here, then open only what the task needs.

| | |
|---|---|
| **Contract (current behavior)** | [SPEC-017](../SPECS/places.md) |
| **Code** | `stacks/places/` (`layers.go`, `tiles.go` map tiles, `shelf.go` what is kept on disk, `areas.go`, `storage.go` saved areas, `mvt.go` tile reader, `kinds.go`, `quick.go` kinds and the owner's row, `find.go`, `names.go` name search, `lookup.go`, `details.go`, `wiki.go`, `hours.go` what is known of a place, `directions.go`, `steps.go` the way to a place, `needs.go`, `narrow.go` filters, `memory.go` position and results, `store.go`, `tool.go`, `tool_details.go`), `backend/internal/app/places_tools.go`, `backend/internal/app/stacks.go` (`placesPolicy`), `frontend/src/components/places/`, `frontend/src/composables/places/`, `frontend/src/utils/places/` |
| **Architecture** | [map](../architecture/map.md) · [contracts](../architecture/contracts.md) · [checklists](../architecture/checklists.md) · [pitfalls](../architecture/pitfalls.md) — search pitfalls for: stack |
| **Decisions (why)** | [ADR-0216](../decisions/ADR-0216-a-places-history-is-received-from-the-owners-phone-and-kept-sealed.md) A history from the owner's phone (proposed)<br>[ADR-0192](../decisions/ADR-0192-a-city-in-the-lab-is-a-real-place-from-our-own-map-or-an-invented-one-and-the-page-looks-the-place-up.md) A city in the Lab comes from our own map or is invented<br>[ADR-0178](../decisions/ADR-0178-around-me-is-a-places-stack-with-a-vector-map-drawn-here-and-read-here.md) A Places stack with a vector map that is drawn and read here · [ADR-0180](../decisions/ADR-0180-more-of-the-map-from-free-open-sources-kept-on-this-computer.md) More of the map from free, open sources, kept on this computer · [ADR-0181](../decisions/ADR-0181-routes-come-from-one-free-public-server-and-live-only-in-a-places-directions.md) Routes from one free public server, only in a place's Directions |
| **Open plans (next)** | [`cross-cutting/places-history-handoff-2026-12-31.md`](../PLANS/cross-cutting/places-history-handoff-2026-12-31.md) (partial: documents drafted, waiting for the owner; nothing built)<br>[`cross-cutting/appearance-and-phone-map-handoff-2026-12-24.md`](../PLANS/cross-cutting/appearance-and-phone-map-handoff-2026-12-24.md) (2026-12-24: the phone map, the weather colours, the Appearance page and the themes are built, on the branch `phone-map-and-themes`; left: merge, deploy, a try on a real phone)<br>[`cross-cutting/weather-panel-and-around-me-handoff-2026-12-23.md`](../PLANS/cross-cutting/weather-panel-and-around-me-handoff-2026-12-23.md) (partial: the first version is merged, the second is on a branch; left: push, merge, deploy, switch on) |
| **Learnings (tried before)** | [`learnings/places.md`](../learnings/places.md) — read before proposing an approach |
| **Evidence (audits, evals)** | _none yet_ |
| **Skills** | — |
| **Guides** | — |
| **Archived plans** | — |
