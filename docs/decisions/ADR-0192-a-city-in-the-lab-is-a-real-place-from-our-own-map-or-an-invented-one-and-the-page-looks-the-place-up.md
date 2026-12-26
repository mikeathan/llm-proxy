---
id: ADR-0192
title: A city in the Lab is a real place from our own map or an invented one, and the page looks the place up
status: accepted
date: 2026-12-26
subsystems: [admin-ui, places, mcp]
supersedes:
superseded_by:
---

# ADR-0192: A city in the Lab is a real place from our own map or an invented one, and the page looks the place up

## Context
A request for a bomb over a city came out as plain boxes on a lawn (owner, 2026-12-26): the library had no city, and a model that writes one by hand for each request writes a poor one. The owner asked for something nearer to a 3D map, without code for one kind of
request, and whether the maps of Around me could be used. They can: the tiles that draw that map hold outlines, heights, streets, water and parks (`docs/learnings/places.md`). But an experiment runs in a frame that is given no data and can ask for none (ADR-0159).
The owner said yes to a real place by name, or just a city, as a part that serves any request.

## Decision
1. **`fx.city` is one part of the Lab's library for every request** (`frontend/src/lab/city.ts`), not a viewer and not a bomb: buildings and streets as numbers, the height at a place, and ways to harm, lower, colour, shake and light it. A model writes what happens there.
2. **One plan, two sources.** A real city and an invented one (modern, old, low houses) are the same plain numbers (`CityPlan`), and one builder, one look and one kind of damage serve both.
3. **The page looks the place up, never the frame.** The place is one plain text in the finished code. The page reads it before the frame starts (`services/lab/cityMap.ts`), finds it by its name alone, without the owner's position, start point or saved places, and reads the
   tiles through this service's own routes. The frame still has no message by which it asks for anything.
4. **The frame is handed numbers**: outlines in metres from the middle, heights, colours, widths. No name, no address, no coordinate, and never as a part of a script. This amends ADR-0159, Decision 2, for experiments of the Lab only.
5. **An experiment never fails for its map.** Where the place is not found, the map cannot be read, is switched off or is nearly empty, the city is an invented one, and the page says so and why under the picture. Under a real one it gives the place it found and the credit of the map's makers.
6. **Heights the map does not know are guessed** from those of the same city, and windows and most colours are made up; the page says that too.
7. **The city shows its own harm** (2026-12-26): burnt ground, stumps, rubble and craters come from `hit` and `crater`, whatever the event was. The first meteor drew a red disc on clean streets, since its ground was flat and nothing could be dug into it. A crater is not made with `ground: false`, where the ground is the page's own.

## Consequences
- Opening an experiment that names a city sends that name to Photon and the squares of the map to OpenFreeMap, as a search in Around me does. A model chose the words, from the request.
- The frame learns nothing it did not know: the map is public, and the place is one its own code names. So a browser that does not keep the frame closed (ADR-0160) gives nothing of the owner's away.
- Places must be switched on for real cities.
- It is no photograph: no trees or roofs as they are, no hills in the town, flat bridges. What lies beyond the edge of the map (suburbs, fields, villages, hills) is invented (ADR-0195). How good it is depends on the map of that town.
- `@mapbox/vector-tile` and `pbf`, which came with MapLibre already, are now named dependencies.
- A message by which the frame asks for a place, or a plan with names or coordinates in it, undoes this decision.

## Alternatives considered
- **Photographic 3D tiles.** Paid only; ruled out by the owner (ADR-0180).
- **The model writes the city each time.** What was poor to begin with.
- **The frame asks for a place while it runs.** Then a script chooses what is looked up, and a name can carry a value out (ADR-0160).
- **The server reads the place and the tiles.** The Lab is core and Places is a stack; the page already talks to both.
- **A place picked by the owner in a field.** One more thing to fill in; the request says it already.
- **Satellite pictures on the ground.** Too coarse in much of the world.

## Links
- ADR-0159, ADR-0160, ADR-0178, ADR-0180, ADR-0188; SPEC-003, SPEC-017.
