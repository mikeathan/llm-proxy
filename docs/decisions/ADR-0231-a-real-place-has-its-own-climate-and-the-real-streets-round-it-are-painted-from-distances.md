---
id: ADR-0231
title: A real place has its own climate, and the real streets round it are painted from distances
status: proposed
date: 2027-01-02
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0231: A real place has its own climate, and the real streets round it are painted from distances

## Context
Every city had the climate of an English meadow: Santorini was green. Round the square of a real city a made-up grid of suburbs stood, though the coarse squares of the map that are read anyway hold its real streets: 29,375 m of small streets on one square of Bath, against 29,426 m on the detailed one.

## Decision
1. **The climate comes from latitude, longitude and height** by a few boxes (`frontend/src/utils/lab/cityClimate.ts`). Only its name goes on to the frame. Two climates are new, `mediterranean` and `boreal`, and a page may ask for one with `climate` on `fx.city`. It sets ground, fields, trees, and the walls and roofs of houses whose colour the map does not know.
2. **Out to 4 km the real streets are one picture of distances** (`frontend/src/lab/land/road/field.ts`): 2048 by 2048 points, each holding how far the edge of the nearest street is. The ground paints streets, pavements, roofs and gardens from it, and houses and trees read the same numbers (`road/plots.ts`). No grid, village or country road is made up there.
3. **Paths, railways, bare rock and sand of the map are drawn** (`CityGround`).

## Consequences
- The picture takes 4 MB. For London, with 14,466 pieces of street, reading the country from the map takes some 0.5 s and building the city with it 0.8 to 1.0 s, on a desktop computer; for Bath 0.2 and 0.7 s. A phone takes longer and was not measured.
- The ground's shader reads one picture more.
- Beyond 4 km the painted grid is still there, in the haze.
- The boxes are coarse: a place near the edge of one may get its neighbour's climate.

## Alternatives considered
- **Streets as strips on the land**: kilometres of them cut along its triangles are far too many triangles and seconds.
- **A picture of the streets themselves**: at 4 m a point a blur from near.
- **A climate service**: the owner wants none.

## Links
- SPEC-003 2.217. Extends ADR-0211 and ADR-0228. [Plan](../PLANS/cross-cutting/lab-land-and-cities-handoff-2027-01-02.md).
