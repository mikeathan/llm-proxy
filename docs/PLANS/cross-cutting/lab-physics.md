---
status: approved
date: 2026-12-26
last_reviewed: 2026-12-26
related_specs: [SPEC-003, SPEC-008]
constitution_references: [II.3, III.3]
related_plans: [lab-experiments, lab-experiments-handoff-2026-12-25]
evidence: Owner, 2026-12-26 - yes to one physics for every scene, with Rapier for solid and soft things; design first. Measurements of the same day, below.
---

# One physics for every scene of the Lab

**Status:** approved by the owner on 2026-12-26. Nothing is built, and Rapier is not a dependency yet. The decision is ADR-0193.

## What the owner gets
Things in a scene fall, hit, stack, roll, float, burn and break by one set of rules, whatever the scene is: a table with six dominoes, a town in a flood, moons round a planet. A model says what a thing is made of; it writes no physics.

## What a page writes
```js
const world = fx.world(stage, { gravity: 'down' })               // 'down', 'none', or [x, y, z]
const box = world.add(mesh, { material: 'wood' })                // size and shape are read from the mesh; the weight from its material
world.add(floor, { fixed: true })
world.pull(planet, 90)                                           // draws every thing to a body, less the farther off
box.push([0, 5, 0]); box.speed([1, 0, 0]); world.onHit((a, b, force) => { ... })
```
**The place decides the physics** (owner, 2026-12-26: "apply physics depending on where the experiment is"). `fx.world(stage, { place: 'moon' })` sets gravity and air together: `earth` (the usual one), `moon`, `mars`, `space` (no gravity, no air) and `underwater` (things are lifted and slowed); `gravity` and `air` set any other place. The model takes it from
the request. **It is for general use, and optional**: a request for only a scene, a picture or an explanation gets no `fx.world`, and loads nothing of it. The names of the places are our proposal, to be tried in P1.

The core knows things (shape, size, weight, material) and forces. It knows no ground, sea or city: each of those joins in by itself when the scene has one.

## Decisions in it
1. **A part of its own**, `physics`, handed only to a page that names `fx.world`. It costs 4.3 MB as text, 1.66 MB compressed, once per visit; every other page loads nothing new.
2. **The page writes as if it were ready at once.** Rapier starts asynchronously (`init()`; its public package offers no other way), but a page's code runs in one go. So `world.add` only notes down what is asked, the world is made when Rapier is there, and the frame's clock
   (`lab/clock.ts`) opens after that. The 30 seconds an experiment has to start hold for this too.
3. **Steps of a sixtieth of a second, always.** The clock hands out steps of many lengths (speed, hurrying, 1e-6 s for a moved input), so the world saves time up and takes whole steps; what is drawn lies between the last two. Then Start again gives the same fall each time.
4. **Start again builds the world anew** from what was noted down, and frees the old one. No snapshot.
5. **One gravity and one scale in a scene.** Today the water falls at 9.8 *units* a second squared, whatever a unit is; in a city of the usual size a unit is 10 m, so its water runs about three times too fast. A page with `fx.world` has one gravity, 9.8 m/s² in the scale of the scene
   (`metre` of `LabSceneShares`; a unit is a metre where nobody says), and its water takes that one too. A page without it keeps the water it has, so no saved experiment changes.
6. **Water, both ways.** A thing is lifted and carried by what `feltIn` (`lab/surf.ts`) says of the water at its place. It pushes water aside by a new call of its own: `block` is for what never moves, it takes the water of a cell away for good.
7. **Limits that are said.** At most 1,000 loose things; a thing that rests sleeps; more than that is refused with a line under the picture, not a slow page.

## Slices, each merged on its own
| Slice | What | Done when |
|---|---|---|
| P0 | Rapier started in the real frame **on the owner's phone** (Brave), with 200 boxes | It starts, and the time of a step is known. If it does not start there: stop, and choose again |
| P1 | The core: solids and soft things, materials, gravity down, none or towards a body, the places, Start again; the builder is told when to use it and when not | A table with dominoes and moons round a planet, both without city or ground; the same drop on the earth, the moon and in space; a request for only a scene comes without physics; the same end twice; both seen by the owner |
| P2 | Water and smoke act on things and things on them; the cars of a city become things | Wood floats, stone sinks, a dropped rock makes a wave; today's flood tests still pass |
| P3 | Rain, snow, dust and wind | Wind moves light things more than heavy ones; snow lies on what is under it |
| P4 | Blasts, breaking and fire; houses fall as pieces | A blast throws, breaks and lights by material; the 1,000 hold |

Every slice brings a table of checks, each effect against each kind of thing (solid, soft, fixed, resting), so that no pair is forgotten.

## Measured
| What | Result |
|---|---|
| 1,000 falling boxes, Chrome on vertex, in a frame with this policy | Rapier 0.21.0 1.0 ms a step, Jolt 1.1.2 2.6 ms, cannon-es 0.20.0 11.3 ms |
| The same equal steps twice (200 boxes, Node) | the same to the last digit; with steps of other lengths, not |
| Start again, 200 boxes (Node) | built anew 1.7 ms; from a snapshot 12 ms to read, 826 KB |
| A unit of 10 m (boxes of 0.1, `lengthUnit` 0.1) | they rest where they should, 0.0499 for 0.05 |
| A pull towards a body, 3 rounds | stays in orbit, 10.0 to 10.7 for a round one of 10: needs a better sum than one push a step (P1) |

**Not measured:** any phone, Firefox, Safari, soft things under load. Rapier's soft bodies (cloth, rope, solids that tear) are there in 0.21.0, but were not tried.

## The owner decided (2026-12-26: yes to all three)
1. Yes to this shape, and to Rapier as a new dependency (Apache-2.0, 1.66 MB compressed, only for pages that use it).
2. Decision 5: real gravity, though things in a city then look slow, as they do from far away.
3. P0 first, on the phone.

## Remaining Work
All of it, P0 first. First file to open: `frontend/vite/frameLibrary.ts` (a new part), then `frontend/src/lab/clock.ts` (it must wait for Rapier).
