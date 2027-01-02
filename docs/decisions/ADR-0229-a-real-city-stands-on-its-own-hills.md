---
id: ADR-0229
title: A real city stands on its own hills
status: proposed
date: 2027-01-02
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0229: A real city stands on its own hills

## Context
A real city stood on level ground (ADR-0211), though the heights of its map already arrive for the country round it. Bath differs by 99 m inside its square and Santorini by 136 m. The owner asked for real hills, if they need no outside service beyond the map that is read today.

## Decision
1. **One height for all: that of the land as it is drawn.** `rise` in `frontend/src/lab/city.ts` reads the triangle under a place. Houses, trees, cars, people, craters and physics ask it. No request is added.
2. **What lies flat is cut along the land's own triangles** (`frontend/src/lab/city/hills/drape.ts`), so that no ground comes through a street.
3. **Water is level, and a street crosses it on a bridge** from bank to bank (`hills/level.ts`, `hills/decks.ts`).
4. **A house keeps its floor level**: it is lifted to the ground and its walls go down to the lowest place under it (`hills/feet.ts`).
5. **A made-up city stays level.** Pages get `city.groundAt(x, z)` and the `y` of each building; `city.heightAt` is the top of what stands there, with the ground in it.

## Consequences
- A town with hills takes about 0.6 s to make, once, where it took 0.23 s.
- The map gives a height about every 24 to 31 m: a terrace wall or a cutting is not in it.
- A saved scene with a `place` that puts things of its own at y = 0 away from the middle can have them under a hill or over a valley. None of the scenes in the repository does; the owner's saved ones were not looked through.

## Alternatives considered
- **Streets laid on sampled heights**: between the samples the land came through them.
- **Ground levelled under each house**: steps all over a slope, and another ground for water and physics.

## Links
- SPEC-003 2.217. Amends ADR-0192 and ADR-0211 (level ground under a real city). [Plan](../PLANS/cross-cutting/lab-land-and-cities-handoff-2027-01-02.md).
