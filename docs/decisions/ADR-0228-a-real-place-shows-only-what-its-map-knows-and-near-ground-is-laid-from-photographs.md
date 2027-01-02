---
id: ADR-0228
title: A real place shows only what its map knows, and near ground is laid from photographs
status: proposed
date: 2027-01-02
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0228: A real place shows only what its map knows, and near ground is laid from photographs

## Context
The owner asked for land and cities that look real: textures with no boxes to be seen, and no parks with an X. In a real city the ground inside its square was painted as its surroundings are, with made-up roofs, gardens and a net of streets, under and between the real ones, and made-up country roads ran across it. Its streets went on past the level ground and hung up to 155 m over the hills of Bath. From near, all ground was one soft noise, and every wall had the grain of a picture of soil, kept so small that the squares of its compression showed.

## Decision
1. **Inside the square of a real city only the map speaks.** No street, garden or country road is made up there, and no house but those of ADR-0230. The ground between is paved by how much of it is under houses (`crowdOf`, `frontend/src/lab/city/perch.ts`), else green. Streets end at the edge of the square's own ground; since ADR-0229 that ground has its hills.
2. **Near ground is four photographs in one picture** (`packedGrain`, `frontend/src/lab/looks/grain.ts`): grass, gravel, rock and sand, measured in metres, each laid twice with a shift so that no repeat is seen. They also decide where one kind of ground ends. From some way off they fade into the colours that are worked out.
3. **A wall is of what its colour says**: brick in courses, stone in blocks, or render.
4. **What is added to an invented town takes no number from the draw that lays it out**: parks go by where they lie, yards by the houses round them. A saved city of towers or an old town keeps every house; one of style `low` changes with ADR-0230.

## Consequences
- Saved scenes get all of it without a new build.
- Where a map knows few houses a place looks emptier than before: a village near Bristol has 64 houses on the map. To fill such places along their real streets is the next slice of the plan.
- The ground's shader reads 9 pictures, of the 16 a phone has; ADR-0231 adds one.
- On an integrated graphics chip a picture takes as long as before, within the spread of the runs (up to 3 ms): a modern city 7.1 ms both before and after, an old town 9.1 and 9.2, land 2.1 and 2.3. An earlier set of runs had cities 1 to 2 ms slower. Not measured on a phone, nor with the processor slowed.

## Alternatives considered
- **A full set of pictures for each material (colour, relief, roughness)**: several times the size of the library, which goes into every scene.
- **Streets laid over the real hills**: the houses would still stand on level ground. Hills under a whole city are the owner's choice (the plan).

## Links
- SPEC-003 2.216. Extends ADR-0192 and ADR-0211. [Plan](../PLANS/cross-cutting/lab-land-and-cities-handoff-2027-01-02.md).
