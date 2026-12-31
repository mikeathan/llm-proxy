---
status: partial
date: 2026-12-26
last_reviewed: 2026-12-26
related_specs: [SPEC-003, SPEC-008]
constitution_references: [II.3, III.3]
related_plans: [lab-experiments, lab-experiments-handoff-2026-12-25]
evidence: Owner, 2026-12-26 - yes to one physics for every scene, with Rapier for solid and soft things; design first. Measurements of the same day, below.
---

# One physics for every scene of the Lab

**Status:** partial. All slices are built on the branch `lab-phone-room` (2026-12-26). Left: Brave on the owner's phone, and pages written by a model. The decision is ADR-0193; how it behaves is SPEC-003 2.171.

## What the owner gets
Things in a scene fall, hit, stack, roll, float, burn and break by one set of rules, whatever the scene is: a table with six dominoes, a town in a flood, moons round a planet. A model says what a thing is made of; it writes no physics.

## What a page writes
The names a page may use are in the builder's prompt (`backend/internal/core/widgetsource/experiment.go`) and typed in `frontend/src/types/lab/physics.ts`.

**The place decides the physics** (owner, 2026-12-26: "apply physics depending on where the experiment is"). `fx.world(stage, { place: 'moon' })` sets gravity and air together: `earth` (the usual one), `moon`, `mars`, `space` (no gravity, no air) and `underwater` (things are lifted and slowed); `gravity` and `air` set any other place. The model takes it from
the request. **It is for general use, and optional**: a request for only a scene, a picture or an explanation gets no `fx.world`, and loads nothing of it.

The core knows things (shape, size, weight, material) and forces. It knows no ground, sea or city: each of those joins in by itself when the scene has one.

## Decisions in it
1. **A part of its own**, `physics`, handed only to a page that names `fx.world`. It costs 4.3 MB as text, 1.66 MB compressed, once per visit; every other page loads nothing new.
2. **The page writes as if it were ready at once.** Rapier starts asynchronously (`init()`; its public package offers no other way), but a page's code runs in one go. So `world.add` only notes down what is asked, the world is made when Rapier is there, and the frame's clock
   (`lab/page/clock.ts`) opens after that. The 30 seconds an experiment has to start hold for this too.
3. **Steps of a sixtieth of a second, always.** The clock hands out steps of many lengths (speed, hurrying, 1e-6 s for a moved input), so the world saves time up and takes whole steps; what is drawn lies between the last two. Then Start again gives the same fall each time.
4. **Start again builds the world anew** from what was noted down, and frees the old one. No snapshot.
5. **One gravity and one scale in a scene.** Today the water falls at 9.8 *units* a second squared, whatever a unit is; in a city of the usual size a unit is 10 m, so its water runs about three times too fast. A page with `fx.world` has one gravity, 9.8 m/s² in the scale of the scene
   (`metre` of `LabSceneShares`; a unit is a metre where nobody says), and its water takes that one too. A page without it keeps the water it has, so no saved experiment changes.
6. **Water, both ways.** A thing is lifted and carried by what `feltIn` (`lab/water/surf.ts`) says of the water at its place. It pushes water aside by a new call of its own: `block` is for what never moves, it takes the water of a cell away for good.
7. **Limits that are said.** At most 1,000 loose things; a thing that rests sleeps; more than that is refused with a line under the picture, not a slow page.

## Slices
| Slice | What | State |
|---|---|---|
| P0 | Rapier on the owner's phone | Done in the web view of an Android app: started in 36 ms, 60 pictures a second, a step 0.68 ms for 200 boxes and 2.81 ms for 1,000. **Not tried in Brave** |
| P1 | Solids, soft things, materials, places, pulls, joins, Start again (`frontend/src/lab/physics/`) | Built |
| P2 | Water and smoke, both ways; the cars of a city (`water.ts`, `particles.ts`, `city/street/cars.ts`) | Built |
| P3 | Rain, snow, dust, wind (`weather.ts`) | Built |
| P4 | Blasts, breaking, fire; houses fall as pieces (`physics/pieces.ts`, `physics/fire.ts`, `city/debris.ts`) | Built |

The checks of effects against kinds of thing are in `frontend/src/__TESTS__/lab/physics.test.ts`.

## Measured
| What | Result |
|---|---|
| 1,000 falling boxes, Chrome on vertex, in a frame with this policy | Rapier 0.21.0 1.0 ms a step, Jolt 1.1.2 2.6 ms, cannon-es 0.20.0 11.3 ms |
| The same equal steps twice (200 boxes, Node) | the same to the last digit; with steps of other lengths, not |
| Start again, 200 boxes (Node) | built anew 1.7 ms; from a snapshot 12 ms to read, 826 KB |
| A unit of 10 m (boxes of 0.1, `lengthUnit` 0.1) | they rest where they should, 0.0499 for 0.05 |
| A pull towards a body, 3 rounds | stays in orbit, 10.0 to 10.7 for a round one of 10: needs a better sum than one push a step (P1) |
| All work of a step, the desktop, mean | 1,000 boxes 1.4 ms; a blast in a city 3.3 (worst 45, when the houses break); things in water 3.6; cloths with a jelly 6.5, before the work of the wind on them was halved |

**Not measured:** soft things and a blast in a city on a phone, Firefox, Safari.

## The owner decided (2026-12-26: yes to all three)
1. Yes to this shape, and to Rapier as a new dependency (Apache-2.0, 1.66 MB compressed, only for pages that use it).
2. Decision 5: real gravity, though things in a city then look slow, as they do from far away.
3. P0 first, on the phone.

## Remaining Work
1. The owner opens an experiment with a world in Brave on the phone, once the service runs this.
2. Pages written by a model with the new rules: one with physics (dominoes, a wrecking ball), one in a city, and one that is only a scene, which must come without `fx.world`.
3. If cloth is slow on a phone: fewer points (`frontend/src/lab/physics/soft.ts`).

First file to open: `frontend/src/lab/physics/world.ts`.
