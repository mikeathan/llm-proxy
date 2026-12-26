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

## Consequences
- A page that uses it loads 1.66 MB more, compressed. No other page does, and no saved experiment changes.
- Starting becomes asynchronous inside the library: the frame's clock waits for it, and pages must not notice.
- Water in a scene with it runs at its real speed, slower than today's in a city.
- A new rule of movement for one kind of thing, outside the core, undoes this decision.

## Alternatives considered
- **Jolt**: smaller (0.96 MB), 2.6 times as slow in our test. **cannon-es**: tiny, 11 times as slow.
- **All of it our own**: stacking, joints and cloth are years of work that exist.
- **Snapshots for Start again**: slower to read than building anew, and handles held by a page would point to the old world.

## Links
- Plan: `docs/PLANS/cross-cutting/lab-physics.md`; extends ADR-0188.
