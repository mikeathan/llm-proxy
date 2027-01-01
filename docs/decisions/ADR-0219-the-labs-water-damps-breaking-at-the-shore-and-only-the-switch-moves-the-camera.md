---
id: ADR-0219
title: The Lab's water damps breaking at the shore, and only the switch moves the camera
status: proposed
date: 2027-01-01
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0219: The Lab's water damps breaking at the shore, and only the switch moves the camera

## Context
The owner (2027-01-01): "on impact the water starts bouncing up and down ... you fixed it in previous pr but it didn't work", and "all camera animation should be off by default and enabled via input only". SPEC-003 2.207 had taken away lumps drawn by the clock. In the owner's tsunami scene (a square of 63 m cells, 586 m deep) three causes were left:
1. The flow itself rang: where a wave met a steep shore or a wall, neighbouring cells rose and sank in turn every 8 s for over a minute. The equations of shallow water have no breaking, so the energy a real wave loses in foam stays as ripples as long as a few cells.
2. Thin water at the edge was drawn 0.12 of a cell above the land, 7.6 m here, and came and went with the film.
3. The heap drawn at a front was as high as the whole sea is deep, and not as the wave.

## Decision
1. **Breaking is a loss wherever water is pressed against water or something solid, for quick waves most of all** (`frontend/src/lab/water/flow/breaking.ts`). It is the same for a shore, a wall, the houses of a city and a hillside; no kind of scene or thing is asked for. Two places are left out because nature does so: the open sea far from any of them, where a wave does not break, and the edge of a flood that runs on to dry ground, where nothing presses back. A long surge heaps up everywhere alike and keeps most of its force. It acts as a head between cells, so it keeps the volume of water and its momentum. Shallow-water solvers of games damp and foam such waves (Chentanez and Mueller 2010); coastal models add an eddy viscosity (Kennedy et al. 2000).
2. **What is drawn is bounded by the flow**: thin water is lifted by no more than its film, and a front's heap is measured from the water's rest.
3. **A great wave over a deep sea has a white front.** A real one is hardly seen out there; in a scene the owner has to find it. This is a choice for the eye and not physics.
4. **The friction of the ground goes by the metre to the power of -2/3**, as Manning's rule has it in units; it went by -1/3. The same flood now runs equally far whatever the length of a metre.
5. **Only "Let the scene move the camera" moves the view.** A button, a choice or a tap of the experiment no longer does. A flight made as the page is built opens at its end.

## Consequences
- Saved experiments get it without being built again. A scene whose button flew the camera now stays where it is.
- What moves quicker than the surge fell by about half near the shore of the owner's island (1.21 to 0.63 m, root mean square, 60 to 90 s after the start; 1.28 to 0.59 m after that), by a third at a wall on the shore, by a quarter between the houses of a city and by 70% before a hillside on dry land. It is less and not gone. The surge itself still takes more than a minute to run off.
- A tsunami floods about 30% less land than before on a steep great island, and runs as far as before up an even beach. How much is right is not known: the rules without a loss know no breaking at all.
- The saved tsunami of `e2e/lab-scenes.visual.spec.ts` was asked whether the middle of its island was wetted. What held there were single squares bouncing in its gorges; it is now asked for more than 50 places along the coast.

## Alternatives considered
- **Damping the whole sea**: waves died before they reached the shore (the law "keeps a wave as high" failed).
- **The same loss for long waves too**: a little calmer still, but a flood came less far up an even beach as well.
- **A loss in the sea alone**: 20% less land flooded instead of 30%, but a flood that struck houses or a hillside on land bounced as before. It tied the physics to one kind of place.
- **A loss for what differs from the cells beside it alone**: 5% less land flooded, but the quick movement fell by a quarter only.
- **The loss only for water that runs off**: no calmer.
- **Blaming the edges of the square**: tested, no gain.
- **Keeping buttons able to fly the camera** (SPEC-003 2.202): the owner asked for the switch alone, and in the saved scene the flight turned its back on the wave.

## Links
- SPEC-003 2.208. Amends 2.202 (camera) and 2.207 (water).
- https://matthias-research.github.io/pages/publications/hfFluid.pdf
- https://data-ww3.ifremer.fr/BIB/Kazolea_Ricchiuto_OM2018.pdf
