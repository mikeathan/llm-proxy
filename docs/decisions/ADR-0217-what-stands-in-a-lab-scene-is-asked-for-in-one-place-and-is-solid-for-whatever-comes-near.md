---
id: ADR-0217
title: What stands in a Lab scene is asked for in one place, and is solid for whatever comes near
status: proposed
date: 2026-12-31
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0217: What stands in a Lab scene is asked for in one place, and is solid for whatever comes near

## Context
Each part of the Lab's library worked out for itself what was ground and what was in the way, and most asked only about its own kind. People walked through
what a page had built, loose things fell through trees and houses of the land, water ran through a page's walls, and rubble sank into roofs. The owner asked
that things meet naturally in any scene a model writes, with nothing written for one scene.

## Decision
We will answer two questions once per scene, on the scene's shares: how high the solid ground is (`lab/field/footing.ts`) and what stands or moves at a
place (`lab/field/solids.ts`). People, animals, cars, lava, bursts, rubble, lightning, pushed boats and blasts ask there.

- **Near loose things all is solid.** `fx.world` makes bodies for the ground as it is drawn, the library's trees, rocks and houses, and the page's own meshes, but
  only near things that move (`lab/physics/around.ts`). A page need not add them.
- **A page's things hold water** where they stand in it (`lab/water/standing.ts`).
- **What is only a look stops nothing:** see-through, unlit (`MeshBasicMaterial`) or marked `userData.unsolid`.
- **Streets have lanes, distance and right of way** (`lab/city/street/`).
- **What stands fixed breaks where it is hit** (`lab/physics/walls.ts`). Its pieces hold each other down to the ground or its ends; those that lose that fall. A pane goes as a
  whole, and so does a shape that is not a simple solid.

## Consequences
- A new part of the library that moves asks these two and needs no list of the others.
- A solid thing drawn with an unlit material can be walked through; the model's instructions say so.
- The library's own city and land houses do not turn flowing water aside, or a flood could not carry them off.
- On a pitched roof of the city a thing rests on the box of the house.

## Alternatives considered
- **Bodies for everything from the start**: thousands of trees and houses, most never touched.
- **Each pair by hand**: what led to the faults.
- **Walls built of many bricks**: hundreds of bodies for each wall, too slow on a phone.

## Links
- Builds on ADR-0193, ADR-0195, ADR-0209, ADR-0215.
