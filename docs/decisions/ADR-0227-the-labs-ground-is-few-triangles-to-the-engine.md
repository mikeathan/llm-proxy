---
id: ADR-0227
title: The Lab's ground is few triangles to the physics engine
status: proposed
date: 2027-01-02
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0227: The Lab's ground is few triangles to the physics engine

## Context
The owner's tsunami slowed down when it struck the land, and no move of the camera helped. Nothing in the Lab is worked out by where the camera is, and drawing took only 4 ms of a picture. The time went to the physics engine: some 250 loose pieces of wreckage lay on a ground given to it in cells of half a metre (ADR-0217), and every piece is held against every cell under it. The step of the physics world took up to 24 ms a picture, and the picture fell to 22 a second.

## Decision
1. **The engine gets the ground in as few triangles as come within 3 cm of it** (`groundOf`, `frontend/src/lab/physics/around.ts`): each square of 16 m is halved only where the ground in it is not even. An even slope is two triangles, the edge of a road small ones only along that edge.
2. **The camera takes no part in it.** What happens out of sight still has to happen, so a scene looks the same from every side and at every replay.

## Consequences
- With the same wreckage the strike of a 25 m wave went from 22 to 30 pictures a second to 43 to 47, the engine itself taking about 6 ms of each.
- The rest of the way to 60 came from another mend of SPEC-003 2.215: most of that wreckage was of houses that fell to water made out of nothing.
- Large triangles lie beside small ones, so their edges do not always meet. Things roll and slide over those lines without a hop: `physics/around.test.ts`.
- A thing may lie up to 3 cm over or in the drawn ground.
- At waves far above the usual (100 m) some 500 pieces press on each other, and the picture still falls below 20 a second on an integrated graphics chip.

## Alternatives considered
- **Working out less where the camera does not look**: what floats or falls out of sight would be in another place on looking back.
- **No look ahead for fast pieces**: made next to no difference at 100 m, and they could then pass through the ground.
- **Pieces afloat that do not meet each other**: about 15% less for each step at 100 m, but they come to lie in each other and would be thrown apart when the water leaves.

## Links
- SPEC-003 2.215. Changes the ground of ADR-0217.
