---
id: ADR-0211
title: The land of the Lab has uses, and a real city stands in its real country
status: proposed
date: 2026-12-29
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0211: The land of the Lab has uses, and a real city stands in its real country

## Context
The owner reported on 2026-12-29 that the land round a city was wrong and empty, with houses and parks that were not
believable away from the middle, and that a real place looked invented past 1.5 km while the camera sees many kilometres.
They asked for one parametrised landscape of city, lakes, woods and villages, for map data with its parks, lakes,
vegetation and heights, and for United Kingdom places as well as United States ones.

## Decision
We will have one description of what each piece of land is used for (`lab/land/use.ts`), shared by the ground's shader,
the houses and the plants, so that the three agree. Round an invented place it is worked out from a seed: lakes, woods,
parks and whole village blocks, set by `lakes`, `forests` and `parks`.

Round a real place it is read from the map: a square 16 km wide (640 cells of 25 m) of water, woods, parks, built-up
ground, farms, roads and works, and the heights of the ground (129 points a side), from the tile service the places
already use (`utils/lab/cityLand.ts`, `services/lab/cityMap.ts`). Single buildings are still read only within the 1.5 km
square; beyond it the ground is painted with roofs and streets where the map says it is built on. The ground is kept flat
under the city and takes its real heights from 1.15 to 2.4 half-widths out.

## Consequences
- No new dependency and no new network destination; a named place downloads about 25 more tiles.
- A real place looks like itself out to 8 km. Past that the land is invented as before.
- Far built-up ground is paint: it has no walls, and reads flat at a low angle.
- What could not be read leaves invented country, with a warning in the frame's console.
- Saved experiments get the new land, because the library is loaded live.
- Reading the country costs 130 to 320 ms for London and Bath, measured in Node, not on a phone.

## Alternatives considered
- **Real buildings out to 8 km**: hundreds of tiles and more houses than a phone can draw.
- **Satellite pictures laid on the ground**: they carry their own shadows and clouds, and nothing could be built,
  flooded or burnt by what they show.
- **Another source of heights**: the terrain tiles of the service already have them.

## Links
- SPEC-003 2.187.
