---
status: partial
date: 2026-12-28
last_reviewed: 2026-12-28
related_specs: [SPEC-003]
related_plans: [lab-engine-2, lab-physics, lab-improvements]
related_adrs: [ADR-0188, ADR-0192, ADR-0195, ADR-0208, ADR-0209]
evidence: Owner, 2026-12-28 - check every saved experiment; some too dark; Manhattan has a lake across the land and no helicopter; land only in the middle; the Wi-Fi plan looks like a disco; the dam collapses and no water reaches the town.
---

# Handoff: audit of the saved Lab experiments

**State:** most of it is built on branch `claude/lab-physics-scale` (one PR; not merged, not deployed). ADR-0209 and SPEC-003 2.185
record it. The table and causes below are what was found **before** those changes.

## Built
One scale; water filled above the sea, walls that go, fixed things as dams; floods bring down houses and trees; wider map water;
spray as drops; a least light under a dark sky; ground no lighter than ground; more trees far out; city walls in blocks; a line
of prompt for flat diagrams. Checked offline on copies of the saved experiments: a patched dam scene floods its village, the
Hudson runs on, Manhattan went from about 48 to 53 fps. **Not** checked: a phone, Safari, a build by a model with the new prompt.

## How it was checked
All 11 saved experiments (one version each, all by one cloud model) were run offline in the real frame shell with the Lab
library built from `main` at `a6921645`, in Chrome on a desktop AMD GPU. Buttons were pressed and some inputs moved. All ran
without a script error, at about 60 fps (Manhattan about 50). **Not** checked: a phone, Safari, a second model. The Manhattan
map was built from the local tiles at a hand-picked centre; the experiment's own saved picture shows the same water.

## Per experiment
| Experiment | What is wrong | Where it comes from |
|---|---|---|
| Dam | Wall breaks, town stays dry for about a minute | Library against prompt, below (1) |
| Manhattan | A flat "lake" with straight edges and houses on it; no helicopter seen | Library (2); helicopter is the request's wording (below) |
| Lighthouse | 50% of pixels near black; no spray or visible break on the rock; no time slider | Request says "at night" and names two sliders; darkness and spray are library and prompt |
| Ship in a storm | Sea looks flat at 100% storm; spray as white balls; windows bloom; 48% near black at 09:00 | Built 2026-12-27, before the library had swell (`waves`) and `fx.ship` (#569): the page made its own 2.2 unit swell over 113 units. **Rebuild first.** Spray is library |
| Wi-Fi plan | Noise; one orange wash; readings 10 dB low | Page, and no guidance (3) |
| Atoll | Sand washed out (7% of pixels pure white at 09:30); lagoon barely reads | Library light or sand, not isolated |
| Tsunami | Floods well, but houses and trees come out untouched; foam in stripes up the hill | Page gives only loose wood to `world.add`; houses and trees are not part of the physics |
| Volcano | Small lava stream on a wide, plain brown land | Page scale, land detail (4) |
| Meteor | Town reads as a carpet from high up; dust cloud low and gone by about 9 s | Page camera, burst |
| Wrecking ball | Works. 778 draw calls | The page adds each brick as its own mesh |
| Falling object | Works, splash included; no Drop button | Page |

## Causes
1. **Scaled scenes slow the water.** The dam page has `fx.world` and `fx.city({ size: 20 })`. A city is always 1500 m wide, so one metre is
   0.0133 units (`city.ts:98`), `fx.world` then sets gravity to `9.8 * metre = 0.13` (`physics/world.ts:131`) and
   `frontend/src/lab/effects.ts:276` hands it to the water. A city with water but **no** `fx.world` sets no gravity and runs at
   an unscaled 9.8, so the two cases disagree. The prompt
   (`backend/internal/core/widgetsource/experiment.go`) tells the model waves go at `sqrt(9.8 * depth)`. Holding gravity at 9.8
   in the running page floods the town within 8 s. **That is a diagnosis, not the fix:** it breaks the shared scale, and the
   whole town ends under water instead of the low fields. Also: the "village" is a 1.5 km town and the dam about 250 m high;
   `water.ts` cannot hold a lake above `level` and let it go (`block` has no inverse), so the page drew a separate lake; and
   `push` does nothing on a dry cell.
2. **Map water.** `frontend/src/utils/lab/cityTiles.ts` reads only the few squares round the centre, so the Hudson ends in
   straight cuts; the suburbs (`frontend/src/lab/land/settle.ts`, `plants.ts`) never see `plan.water` and build on it.
   Helicopter: the request says "seen from a slowly circling helicopter", the page made the camera that. It does circle, about
   18° in 10 s. `fx.vehicle` has only car, truck and bus. `OrbitControls.autoRotate` counts frames, not the Lab's clock.
3. **Wi-Fi.** `10 ** ((txPower - 10) / 10)` should be `10 ** (txPower / 10)`: all readings are 10 dB low. The colour range is
   fixed at -95 to -25 dBm while the rooms read -32 to -52; heat is painted outside the house; 60 rays pulse as loose dots.
   With 5 GHz and concrete the map reads far better. Better: banded quality colours with contours, clipped to the house, one
   wavefront that dims at walls, rays behind a switch. Fix the 10 dB and the colour range **together**: correct readings are
   about -22 to -42 dBm, which the fixed range washes out even more.
4. **Land thins out.** Fixed budgets (4200 trees, 420 rocks, 2600 tufts) over 5 sizes; tufts stop at 0.75 sizes
   (`land/plants.ts`). Near and far shapes and behind-camera culling **already exist** (`land/stands.ts`). Missing: scatter by
   cell round the camera from a seed, and a third, cheap far tier (impostors or canopy colour in the soil). City scenes draw
   about 1.5 M triangles and I found no level of detail for buildings, so that is where the budget would come from. Also: a
   page's own `height` function runs on beyond its square (the dam valley walls go to the horizon as straight bands).
   Pulled far back: the tsunami island's rain is a small box and the sea turns flat grey; the volcano's sea and far land
   merge into one orange sheet; the meteor city is a round patch on bare fields; the dam land shows no trees. City buildings
   are not culled to the view either (`city.ts:121`, `:181` set `frustumCulled = false`).
5. **Spray** from `fx.particles` and `splash.ts` looks like cotton balls, bright white even at night.

## Left, in order
1. **Owner:** merge and deploy, then build the dam, Manhattan, lighthouse, ship and Wi-Fi experiments again. The saved dam page
   draws its own lake and lets no water through; only a new build uses `fill` and the fixed blocks.
2. Water does not break a fixed thing by its force; a page lets the breach go (ADR-0209).
3. A real city's cars and a `vehicle` helicopter: `fx.vehicle` has no aircraft; `autoRotate` counts frames, not the Lab's clock.
4. Land: a third, cheaper far tier (impostors), and city level of detail. More detail costs frames that have to come from there.
5. Surf against rocks in a storm (the lighthouse); banded `g.heat`.
6. The dam village is now about 440 m and the flood takes all of it: tune `WRECKS` in `washaway.ts` if that is too strong.
7. The lighthouse and the storm get a slider of the hour only when built again (the prompt asks for it now).
8. A flood's thresholds were judged on the dam scene alone.

## Added later on 2026-12-28 (ADR-0210, SPEC-003 2.186): on branch `claude/lab-blasts-flood-towns`
Built: `fx.strike`, spray on breaking water, city squares with far boxes, wider inputs and a nuclear example. Checked on a
desktop AMD GPU with the saved dam and tsunami pages and test pages for the blast. **Not** checked: a phone, Safari, a build
by a model with the new prompt. Irregular towns, near shadows and a camera jolt are built too. The lava and two phone
visual tests fail now and then, on `85f3661b` as well. Left, in order:
1. **Owner:** review and merge the pull request, deploy; then build the meteor, tsunami and dam experiments again.
2. Flood: the body behind the front, and houses of a page's own that give way. A breaking front and wreckage are built.
3. Buildings: rooms behind windows and fuller village houses are built; roof and wall grain is not.
4. Ideas from game engines, not built: pre-broken buildings, a ring of condensation at the front.
5. Villages and land: a third, cheaper far tier (impostors) and plants scattered by square round the camera.

## Traps
- A screenshot taken after skipping ahead does not show `autoRotate`: play in real time to judge the camera.
- Measure the dam scene with its buttons pressed: it is the one that loads water, physics and a city together.

## Open first
`frontend/src/lab/water/washaway.ts` and `frontend/src/lab/physics/dams.ts`.
