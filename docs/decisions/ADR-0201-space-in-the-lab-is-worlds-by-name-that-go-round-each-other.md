---
id: ADR-0201
title: Space in the Lab is worlds by name that go round each other
status: proposed
date: 2026-12-27
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0201: Space in the Lab is worlds by name that go round each other

## Context
A solar system built in the Lab wrote some 20 textures, rings, an air, stars and a Milky Way by hand: 1,128 lines, most of a long build (2026-12-27).

## Decision
`fx.space` gives stars, suns and worlds: ours by name, others by kind (rocky, gas, ice, lava, ocean). A page says what goes round what, how far and in how many seconds. Surfaces are worked out in the frame, day and night come from the sun of the scene, and the real figures are at hand as `space.facts`. It is a part of its own, loaded only by a page that names it.

## Consequences
- Sizes and distances are the page's own, and it has to say so: true ones leave the planets too small to see.
- Ways are ovals by Kepler's laws, worked out for any moment. Worlds do not pull at each other.

## Alternatives considered
- **Photographs of the planets**: large, and the frame can load no picture.
- **True gravity**: it drifts, and a page could not say where a planet is at a time.

## Links
- Plan: [`lab-improvements.md`](../PLANS/cross-cutting/lab-improvements.md); extends ADR-0188. Code: `frontend/src/lab/space/space.ts`, `frontend/src/lab/space/`.
