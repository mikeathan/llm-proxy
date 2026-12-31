---
id: ADR-0215
title: What happens in a Lab scene is written into one field that every kind of thing reads
status: proposed
date: 2026-12-30
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0215: What happens in a Lab scene is written into one field that every kind of thing reads

## Context
Each event called each kind of thing by hand: a blast called the city, the land and the ruins, and the city called its cars, ground, trees and people. A
missed pair was a bug, for example people who strolled again nine seconds after a nuclear blast. The owner approved the laws and the design of the one
engine ([plan](../PLANS/cross-cutting/lab-one-engine.md)).

## Decision
We will keep one field per scene (`frontend/src/lab/field/field.ts`), held on the scene so that the separately built parts of the frame's library share
it. A cause writes what reaches a place (how hard, how hot, how far) and names no kind of thing. A kind of thing registers once, in bulk, and reads it
by what it is. Living things do not register: they ask the field whether harm was done where they are, and that stays until the scene is put back.
Calls a page already makes (`city.hit`, `city.crater`) stay and write into the field.

Blast, fire, floods, lava and shaking go through it. The water, wildfire and `fx.world` solvers are kept; the field carries what they do to other
kinds of thing. Water in three dimensions is not part of it: the owner dropped it after the plan's trial (2026-12-30).

## Consequences
- A new kind of thing meets every blast by registering; a new cause reaches every kind by writing.
- A page's `city.hit` now also reaches what the page built, fx.life and fx.world, not only the city.
- Flood water no longer switches off all burning round a hit: only what stands in water is spared.
- Without air (`fx.world` on the moon or in space) a strike throws only what is within its crater.
- A blast is a rule of distance, not a grid. What shields is asked of one line: a hill of the land, or a solid thing of the page, between the blast and the
  thing (`lab/field/shelter.ts`, given with the cause). The library's own city and land houses shield nothing.

## Alternatives considered
- **A grid of pressure over the ground**: too coarse or too slow over the kilometres a great blast reaches.
- **Keep the pairs and add the missing ones**: what led to the faults.

## Links
- Plan: `docs/PLANS/cross-cutting/lab-one-engine.md`; builds on ADR-0188, ADR-0193, ADR-0210, ADR-0213.
