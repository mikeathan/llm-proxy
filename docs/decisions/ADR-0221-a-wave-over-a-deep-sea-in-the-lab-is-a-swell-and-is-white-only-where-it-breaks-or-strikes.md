---
id: ADR-0221
title: A wave over a deep sea in the Lab is a swell, and is white only where it breaks or strikes
status: proposed
date: 2027-01-01
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0221: A wave over a deep sea in the Lab is a swell, and is white only where it breaks or strikes

## Context
The owner (2027-01-01), of a tsunami that came over the open sea as a wide band of foam: "should not it be a wave approaching and not foam ... doesn't the foam happen on impact", and "if the rule is wrong let's change it". ADR-0219 (3) had painted a white crest on every wave 1.5 m high, over any depth, "a choice for the eye and not physics", and
ADR-0220 kept it. With the settings of the owner's scene (15 m over 586 m, cells of 84 m on a phone, a made round island) that rule gave all of the foam over the deep sea: up to 542 of 1,762 cells, and none without it. There the wave is 0.06 of the depth high, where one breaks at 0.78, and rises at 0.07 of its
own speed, where breaking begins by 0.65. A test asked for the white crest, and so kept the fault.

Taking the rule out alone was tried for ADR-0220 and left no wave to be seen and hardly any foam at the coast. Both had causes of their own: the face of so long a wave leans by 0.06, where the shading of a face began at 0.06; and the strip of a steep shore where a wave breaks is narrower than a cell.

## Decision
1. **No white crest over deep water.** The rule is gone, and tests ask for none over a deep sea.
2. **A wave breaks over the part of a cell that is shallow enough for it** (`shoals`, `frontend/src/lab/water/surf.ts`), from the height of the wave and how the bed comes up within the cell, after McCowan's 0.78.
3. **Water that is stopped by what stands out of it is white** (`struckAt`): a cliff, a wall, a house or a hillside, by how fast it runs or climbs there in metres a second.
4. **The first white of a rising front begins at 0.3 of the speed of its waves** and is whole at 0.65 (it was 0.15 and 0.65).
5. **The face of a wave that stands metres over the still sea is dark at a small lean** (`frontend/src/lab/effects.ts`), so a swell is seen by its shape.

## Consequences
- Saved experiments get it without being built again. In the owner's scene a dark swell comes in and turns white along the shore as it strikes.
- The pale patches left behind the wave were scraps of the old foam as it faded, and are gone with it.
- A 15 m wave climbs a lone wall in 60 m of water at 0.8 m/s and leaves streaks and no white water.
- From far off a wave is harder to find than a white band was. Its height is not drawn larger than it is.
- Known limits: the front of a wave is at least three cells long (about 250 m on a phone in that scene), so it is a swell and not a wall; a height field cannot curl over. A real tsunami over a deep sea is under a metre high and not seen at all: the 15 m is the scene's own choice.
- The speeds at which struck water whitens, and the lean at which a face is dark, are chosen by eye.

## Alternatives considered
- **Keeping a fainter crest**: still foam where nothing breaks.
- **Asking how fast water runs at a wall alone**: on a wide grid it has slowed before the last cell, and a struck wall stayed clear.
- **A shallow shelf round each island**: a wave would slow and grow as it does in life, but the land of every saved scene would change. The owner wants it only where a scene asks for it, so it is a change of its own.

## Links
- SPEC-003 2.210. Replaces ADR-0219 (3); amends ADR-0220 (2).
- https://noaa.gov/jetstream/tsunamis/tsunami-propagation/jetstream-max-tsunamis-vs-wind-waves
- https://matthias-research.github.io/pages/publications/hfFluid.pdf (2.4.2: a cell breaks where it is steep, rises fast and is the top of a wave, all three)
