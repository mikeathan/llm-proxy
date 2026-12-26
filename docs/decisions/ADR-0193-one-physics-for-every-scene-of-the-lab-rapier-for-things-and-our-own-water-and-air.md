---
id: ADR-0193
title: One physics for every scene of the Lab, Rapier for things and our own water and air
status: accepted
date: 2026-12-26
subsystems: [admin-ui, mcp]
supersedes:
superseded_by:
---

# ADR-0193: One physics for every scene of the Lab, Rapier for things and our own water and air

## Context
Each part of the Lab's library moves things by rules of its own: cars float by one, houses fall by another, and a model writes a third for what it adds. They do not meet: a thing dropped into the water makes no wave. The owner asked for one physics for any scene (2026-12-26).

## Decision
We will add one core that knows things (shape, size, weight, material) and forces, on Rapier (`@dimforge/rapier3d-compat`) for solid and soft things. Water, smoke, weather and space stay our own and act on the core and it on them. It knows no ground, sea or city.
It is a part of the frame's library that only a page which names it is handed. It moves in equal steps, starts again by being built anew, and gives a scene one gravity and one scale, by where it takes place (the earth, the moon, space, under water). A request for only a scene does without it. The detail is in the plan.

**As built** (2026-12-26):
1. **Parts meet through the scene, not through each other.** Water, wind, rain, the city and the world leave what others may ask for on the scene (`LabSceneShares`); each works alone, in any order.
2. **How fast a hit was is worked out from the speeds before the step**, not from the force of it: a stack at rest pushes hard and hits nothing. What breaks goes by that speed and by which of the two is heavier.
3. **A broken thing is cut from its own solid form**, by the same chance each time, so its pieces fill it and Start again breaks it alike.
4. **A thing pushes aside half the water it takes up, little by little.** All of it at once made the water throw what lay in it.
5. **Weather is drawn by the effects part and needs no engine**: a snowy scene to look at stays light. A picture from above, four times a second, says what has a roof over it.
6. **The first picture waits for the engine**, so that a page cannot tell that it was ever missing.

## Consequences
- A page that uses it loads 4.4 MB of text more (1.66 MB compressed). No other page does, and no saved experiment changes.
- Starting becomes asynchronous inside the library: the frame's clock waits for it, and pages must not notice.
- Water in a scene with it runs at its real speed, slower than today's in a city.
- A new rule of movement for one kind of thing, outside the core, undoes this decision.

## Alternatives considered
- **Jolt**: smaller (0.96 MB), 2.6 times as slow in our test. **cannon-es**: tiny, 11 times as slow.
- **All of it our own**: stacking, joints and cloth are years of work that exist.
- **Snapshots for Start again**: slower to read than building anew, and handles held by a page would point to the old world.

## Links
- Plan: `docs/PLANS/cross-cutting/lab-physics.md`; extends ADR-0188.
