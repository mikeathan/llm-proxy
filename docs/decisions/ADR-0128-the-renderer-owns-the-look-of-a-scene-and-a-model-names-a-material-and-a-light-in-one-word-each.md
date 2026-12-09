---
id: ADR-0128
title: The renderer owns the look of a scene; a model names a material and a light in one word each
status: accepted
date: 2026-12-09
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0128: The renderer owns the look of a scene; a model names a material and a light in one word each

## Context
A scene drew every solid as a flat colour under one directional light and a strong ambient light: no shadows, no reflections, default roughness, coarse
curves and hard box edges. A model could not ask for anything better, because the contract (ADR-0125) had no field for it. The owner wanted smooth, softly
lit scenes with shadows and colour, and asked whether that makes the prompt bigger.

## Decision
1. **The renderer owns the look** (`utils/canvas/sceneLook.ts`, `sceneMaterials.ts`, `sceneWorld.ts`). Every scene, with no change to what a model writes, gets: neutral tone
   mapping (a model names exact colours, and ACES would shift bright reds and yellows), an environment built in the browser from three.js's own `RoomEnvironment` (reflections,
   no file and no request: nothing leaves the page), a sky/floor light plus one shadow-casting key light, rounded box edges and finer curves.
2. **The words live in the contract, the numbers in code** (ADR-0125). `scene_contract.json` gains `material` (`matte|glossy|metal|glass|glow`) and `opacity` per solid, and `background`,
   `lighting` (`studio|sunset|night`) and `ground` for the scene. Each word has a few usual names that are only tolerated (never put in the prompt); a word is looked up in a Map or by own
   key, so text such as `constructor` is never a hit. A solid with no word is satin. Roughness, metalness, opacity and colours are tables in code.
3. **Shadows are fitted to the frame.** The key light's shadow camera is sized from the framed sphere (its default covers a few units; a scene may be a thousand wide), and `normalBias`
   scales with it. The ground is a plane that shows only shadows (`ShadowMaterial`), a hair under the lowest solid inside the frame; `ground: false` removes it (things in space).
   The ground, lights and light target are tagged `userData.stage`, and `frameOf` frames the solids only (it takes the union of the solids' boxes, not the whole world's).
4. **One environment per context.** A texture belongs to the WebGL context that made it: `environmentFor(gl)` caches one in a WeakMap, both renderers set `world.environment` at every draw,
   a world's `dispose` never frees it, the solids live under one `solids` root group beside the staged lights and ground (`ROOT`, groups frame as one unit), and a lost context frees its entry. Shadows and tone mapping are set when a renderer is made (`configureRenderer`), never toggled later (that recompiles materials).
5. **Limits for a phone**: glass is opacity, not transmission (transmission renders the scene twice, and contexts are pooled); glow is an emissive colour, with no extra light and no bloom pass inline (ADR-0129 adds bloom on a still or expanded view only); from
   `SCENE_HEAVY_OBJECTS` (60) solids the coarse counts return (no rounded boxes) so a shadow pass over hundreds of solids stays affordable. A plane, glass, glow and a solid at 0.6 opacity or less cast no shadow.

## Consequences
- Prompt cost, measured on the rendered General profile PICTURES line: 312 to 473 characters (+161, about 40 tokens). Under ADR-0126 an 8k window gives memory that much less. Tier 0 (the look itself) cost nothing; the words cost all of it.
- Every scene picture changes; the visual baselines hold no 3D scene (checked), so none is regenerated.
- A model that writes no new field gets the better look anyway.

## Alternatives considered
- **Raw numbers** (`roughness`, `metalness`) **in the contract**: more tokens and small local models set them badly; a short word list is reliable.
- **Bloom for glow inline**: an `EffectComposer` per pooled context; not worth it. Built later for the still and expanded views only (ADR-0129).
- **Texture or model URLs**: a fetch is network egress (CONSTITUTION); only generated surfaces.
- **ACES tone mapping**: the filmic look desaturates the exact colours models name.
- **Ambient light as the fill**: flattens every surface; a hemisphere light keeps shading.

## Links
- Amends ADR-0125 (the contract gains words) and ADR-0124 (what a scene may say); builds on ADR-0127 (the pool). SPEC-003 changelog 2.115; learnings `docs/learnings/admin-ui.md`; `__TESTS__/utils/canvas/sceneLook.test.ts`.
