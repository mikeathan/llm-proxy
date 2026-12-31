---
id: ADR-0197
title: A thick liquid in the Lab is one simulated layer for any scene, and bright colours keep their hue
status: proposed
date: 2026-12-27
subsystems: [admin-ui, mcp]
supersedes:
superseded_by:
---

# ADR-0197: A thick liquid in the Lab is one simulated layer for any scene, and bright colours keep their hue

## Context
The owner found the lava, the explosions and the physics of a volcano wrong (2026-12-27; `docs/learnings/admin-ui.md`). The library had thin water and nothing thick, so the model drew lava as 145 glowing stones. Its orange came out pink, because three.js's neutral tone mapping mixes white into what is brighter than white. The owner asked for work that serves any scene and not only a volcano.

## Decision
We will add `fx.liquid`, one simulated layer of a thick liquid over any ground: lava, molten metal, mud, oil, honey or slime.

1. **It creeps by the cube of its depth** and stands where the slope is too little for its stiffness, so it runs as streams with a steep front. What is hot stiffens, hardens to rock, and is ground to what comes after it.
2. **All its sizes are shares of the scene's**, so a cake and a mountain behave alike and a page names no viscosity. `rate: 1` is an ordinary stream.
3. **It meets the rest through the scene** (ADR-0193): it burns `fx.land`, fills its craters, and is quenched and steams in water. Each kind has a weight: it carries the things of `fx.world`, floats the light and sinks the heavy, and what is hot lights what burns. Mud, which does not burn trees, fells them. It goes round the houses of `fx.city`, and the heavy kinds bring them down by their depth in metres. The page writes nothing for any of this.
4. **A source may be poured from a height** (`from`): a strand that is only drawn falls, and feeds the layer once it has landed.
5. **The stage has a tone mapping of its own** (`frontend/src/lab/stage/tones.ts`): a bright colour keeps its hue, and turns to yellow and white only as it gets much brighter. What is not bright is unchanged, and so are the chat's scenes.
6. **Heat is one colour scale** (`frontend/src/lab/looks/heat.ts`), also for things of `fx.world` that are given `hot`.

## Consequences
- Saved scenes get the colours, and smoke in their first picture, without being built again. Very bright colours in them look a little different.
- It is a height over a ground: a strand falls straight, and there are no drips from an edge, no overhangs, and nothing runs down an upright wall.
- It moves things and things do not move it: a boulder makes no dent and dams nothing. The houses of `fx.land` are burnt by what is hot and not brought down by mud. Things a page places without `fx.world` are not moved; it asks `depthAt` for those.

## Alternatives considered
- **Lava only**: the same work for one kind of scene.
- **A thicker setting of `fx.water`**: its rules are those of waves, and it neither stands on a slope nor hardens.
- **Particles joined to a surface**: drips and pours well, but too slow for a hillside on a phone.
- **Only better rules for the builder**: it writes the flow without seeing it, as it did here.

## Links
- Extends ADR-0188, ADR-0193 and ADR-0195. Code: `frontend/src/lab/liquid/liquid.ts`, `frontend/src/lab/liquid/`.
