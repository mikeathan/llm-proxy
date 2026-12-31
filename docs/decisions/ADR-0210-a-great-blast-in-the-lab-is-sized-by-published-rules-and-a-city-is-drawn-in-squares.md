---
id: ADR-0210
title: A great blast in the Lab is sized by published rules, and a city is drawn in squares
status: proposed
date: 2026-12-28
subsystems: [admin-ui, mcp]
supersedes:
superseded_by:
---

# ADR-0210: A great blast in the Lab is sized by published rules, and a city is drawn in squares

## Context
The owner reported on 2026-12-28 that a 100 m meteor over a city made a small cloud. The saved page had set its own crater
(360 m wide) and blast (700 m). By Collins, Melosh and Marcus (2005) such a stone at 20 km/s is about 75 megatons: a crater
of 2.4 km and wooden houses flattened to 21 km. The owner also asked for nuclear bombs by type, many more inputs, a better
flood, and large cities and land that stay fast.

## Decision
We will keep the sizes in the library and not in prompt advice. `fx.strike` takes a meteor (size, speed, angle, what it is
of) or a bomb (by name or kilotons), works out what it reaches (`lab/events/blastSize.ts`) and draws all of it. Water that breaks
throws spray by itself. A city is drawn in squares of 260 m: outside the view none, far off a box for each building, and
the full walls of a square are made when the camera first comes within 750 m (450 on a phone), two squares at a time while the view moves. A made-up city may be 4 km, and the land round a city is drawn to 150 km, with the air cleared by no more than seven times its usual depth, so that no
edge of it shows: where the air is cleared, the sky below the horizon stays as pale as the far haze (`lab/effects.ts`). No town or village is round: `lab/land/outline.ts` says how far each reaches each way, for its buildings and for
the shader of its ground alike.

Game engines' code is licensed for their engines, so their published methods are built here instead: the breaking front is
drawn onto the height field (`lab/water/bore.ts`; the solver is unchanged, as its front is a soft ramp by nature), and rooms behind
windows are interior mapping (van Dongen 2008).

## Consequences
- A page cannot get the scale of a blast wrong; its figures are rough and say so.
- Time is compressed (the front takes seconds, not a minute) and the cloud is drawn no higher than the view needs.
- A saved page changes only when it is built again, except for what the library draws by itself: spray, foam and the flood
  front, wreckage, the city's squares and rooms, and the village houses.
- The front's heap also lifts what floats on it. Houses a page makes itself still do not break.
- What goes into the bloom is capped at 6 (`utils/canvas/sceneEffects.ts`, also used by canvas scenes): the heaped water's few
  enormously bright pixels were spread into balls of light.
- Damage reaches the drawn world only; beyond the land's edge there is nothing to flatten.
- Far buildings have no rooftop plant or masts, and an L-shaped or courtyard building is a full box from far off.
- The camera draws back no more than 13 km, so the largest strikes differ by their crater and figures more than by their cloud.
- Invented cities keep every building's numbers in memory, so 4 km costs more to make than 1.5 km.

## Alternatives considered
- **Prompt rules for blast sizes**: the saved pages show a model guesses and caps them.
- **A game engine or a new LOD library**: a new dependency needs the owner's approval, and three.js has what is needed.

## Links
- Collins, G. S., Melosh, H. J., Marcus, R. A. (2005), Meteoritics & Planetary Science 40, 817-840.
- SPEC-003 2.186.
