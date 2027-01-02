---
id: ADR-0223
title: A river under a flood in the Lab is a part of the flood, and the edge of the water is no wall
status: proposed
date: 2027-01-01
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0223: A river under a flood in the Lab is a part of the flood, and the edge of the water is no wall

## Context
In the owner's saved dam scene (1.6 km wide, a river 50 m wide) the flood reached the edge of the water's square and a trench stood open there along the river, between two walls of water, and a white stripe lay on the flood wherever the river ran under it. All water that stands still in a scene was taken
for open sea. So the outer six squares drew the river down to its own level, 4 m under the plain, while its banks lay under 17 to 27 m; and its foam was made by the rule for a wave over a still sea.

Two more faults made the flood heap up before the edge, to two or three times its depth. The loss where water breaks (ADR-0219) counted what comes into the outer squares and not what leaves them over the edge, and pushed back. And land that rose to the edge by more than a thousandth of a square was a closed wall.

## Decision
1. **Still water is a river by its width**, from bank to bank in four directions: wholly up to 1/12 of the square, and a sea from 1/6 on (`channelsIn`, `frontend/src/lab/water/flow/channels.ts`). What runs out of the square without a second bank is sea, and the sea reaches into a bay or a river's mouth, less and less.
2. **A river counts as flood by how far the flood stands over it** (`drowned`, 0 to 1, whole at half its own depth). By as much it is not drawn to rest at the edge, goes out as fast as it came, is as brown, as white and as stained as the flood, and throws spray only at a front.
3. **Nothing breaks in the outermost squares** (`flow/breaking.ts`).
4. **Water on land goes out over the edge at its own speed or that of its waves, the faster of the two**, less by how far the land beyond would hold it: that is taken to go on rising for three squares (`UPHILL`, `water/water.ts`).
5. **Beyond the square a flood levels out** (`flow/spread.ts`): its height there is the mean along the edge, over a longer stretch the farther out. Waves of a sea go on as they run. The sheet outside also carries the stain of the flood, by which water is drawn as one.

## Consequences
- In that scene, some 45 to 50 s after the break, the surface along the edge lay between -4 and 26 m, and now between 5 and 12 m, as it does 100 m further in (3 to 11 m). Saved experiments get it without being built again.
- Sea waves are as they were: waves of 15 and 100 m against a star-shaped island, a coast and a bayed coast flood the same squares (within 2 of 631), with their highest water within 5% and their foam within 1%.
- A hollow cut by the edge holds only as much as three more squares of its own slope would.
- Beyond the edge the flood lay in straight folds to the horizon, and a pale line ran along the edge, where its froth turned from brown to white. Both are gone.
- Known limits: a river wider than 1/6 of the square is still a sea; the mud a flood leaves on a slope ends in straight steps.

## Alternatives considered
- **Banks that lie under water at the edge make a flood of what lies between them**: made one of a whole sea between two flooded coasts.
- **Width alone, without the reach of the sea into bays**: foam in the bays of a struck island swung more often than its test allows.
- **Levelling out as fast as the distance grows**: the first line beyond the edge stood off a steep front at it by half a square (`laws/edge.test.ts`); half as fast holds.
- **Laying the sheet of the water on the land one square further, so that stains fade**: the sheet is coarser than the land and still went into it in straight cuts, with more brown blocks than before. The mud has to be painted on the ground itself.
- **Only letting more out at the edge**: left the heap, whose cause was the loss by breaking.

## Links
- SPEC-003 2.212. Amends ADR-0219. Tests: `frontend/src/__TESTS__/lab/laws/channel.test.ts`, `frontend/src/__TESTS__/lab/water/spread.test.ts`.
