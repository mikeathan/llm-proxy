---
status: partial
date: 2026-12-28
last_reviewed: 2026-12-29
related_specs: [SPEC-003]
related_plans: [lab-physics, lab-engine-2, lab-scene-audit-handoff-2026-12-28]
related_adrs: [ADR-0193, ADR-0208, ADR-0210]
evidence: Owner, 2026-12-28 - the water is not realistic; cities, towns and villages look cheap; use what Unity and Unreal do; we want a realistic simulation engine.
---

# A more realistic Lab: what game engines do, and what of it we take

**State:** built (SPEC-003 2.186): the flood front (`lab/water/bore.ts`), wreckage (`lab/water/wreckage.ts`), rooms behind
windows (`lab/city/look.ts`), fuller village houses (`lab/land/houses.ts`), towns and villages that are not round
(`lab/land/outline.ts`), shadows that follow the view and a camera jolt. The rest is not started.

Engine code and assets are licensed for use inside their engines, so none is copied. The methods are published and are built
here. The Lab draws with `three.js` (WebGL) in a sandboxed page, on phones as well, and solid things already move on Rapier
(ADR-0193), so a method is taken only where it pays on that.

| Method | Where it comes from | In the Lab |
|---|---|---|
| Large world in cells, far cells as stand-ins | Unreal [World Partition and HLOD](https://dev.epicgames.com/documentation/unreal-engine/world-partition-in-unreal-engine) | Cities built (ADR-0210). Land: not yet |
| Water as a height field, with particles where it cannot hold the shape (breaking, spray, foam) | [Chentanez and Müller 2010](https://matthias-research.github.io/pages/publications/hfFluid.pdf); Unreal [Niagara Fluids shallow water](https://dev.epicgames.com/documentation/unreal-engine/fluid-simulation-in-unreal-engine-overview) | Built: height field, foam, spray, breaking front and wreckage |
| Rooms behind windows with no geometry (interior mapping) | [van Dongen 2008](https://joostdevblog.blogspot.com/2018/09/interior-mapping-real-rooms-without.html) | Built |
| Walls broken into pieces before they are needed | Unreal [Chaos geometry collections](https://dev.epicgames.com/documentation/unreal-engine/geometry-collections-user-guide) | Not started. Pieces are thrown from fallen houses (`city/debris.ts`) |
| Far trees and houses as flat pictures, plants scattered by cell | Engine impostors and foliage tools | Not started |
| Shadows in several distances, darkening in corners | Cascaded shadow maps, screen-space ambient occlusion | Not started. Measure on a phone first |

## Unity, looked at on 2026-12-28
| Unity practice | Source | In the Lab |
|---|---|---|
| A fixed physics step, sleeping bodies, continuous collision for what is small or fast | [Physics CPU optimisation](https://docs.unity3d.com/Manual/physics-optimization-cpu.html) | Had all three (`lab/physics/world.ts`) |
| Screen-space ambient occlusion | [HDRP features](https://docs.unity3d.com/Packages/com.unity.render-pipelines.high-definition@16.0/manual/HDRP-Features.html) | Had it (`lab/stage/shade.ts`) |
| Shadows kept sharp over a shadow distance, in cascades | HDRP features, as above | One cascade that follows the view built (`lab/stage/shadowReach.ts`). More cascades: not built, they draw the shadows several times over |
| A camera impulse from an explosion (Cinemachine Impulse) | Unity's Cinemachine package (no page read) | Built (`lab/impulse.ts`) |
| Height fog and aerial perspective | HDRP features, as above | Haze by distance only. Height fog not built |
| Instancing, levels of detail, leaving out what is hidden | [Draw call methods](https://docs.unity3d.com/Manual/optimizing-draw-calls-choose-method.html) | Instancing and far stand-ins had; occlusion culling not built |

## Needs the owner's yes
- **WebGPU** (`three.js` has a renderer for it): larger water and particle counts, but a second renderer and a fallback to keep.
- Any new dependency.

## Limits to keep saying
The blast follows published fits and the water is a shallow-water approximation. They are good to look at and right in order of
size; they are not engineering tools.

Land and cities go on in [their own handoff](lab-land-and-cities-handoff-2027-01-02.md).

## Left
1. Flood: the body behind the front is still a muddy sheet; houses a page makes itself do not break.
2. Roofs and walls of village houses are flat colour.
3. Land: a third, cheaper far tier and plants scattered by cell. Land uses and the real country round a real place are
   built (ADR-0211); far built-up ground is paint only.
4. Pre-broken walls.
5. Shadows and ambient darkening, measured on a phone.
