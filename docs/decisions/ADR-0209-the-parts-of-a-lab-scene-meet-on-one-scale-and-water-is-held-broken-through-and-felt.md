---
id: ADR-0209
title: The parts of a Lab scene meet on one scale, and water is held, broken through and felt
status: proposed
date: 2026-12-28
subsystems: [admin-ui, mcp]
supersedes:
superseded_by:
---

# ADR-0209: The parts of a Lab scene meet on one scale, and water is held, broken through and felt

## Context
The owner asked on 2026-12-28 for physics that works for whatever is asked. An audit of the saved experiments
([plan](../PLANS/cross-cutting/lab-scene-audit-handoff-2026-12-28.md)) found that each part worked alone and failed together. A dam scene never
flooded: `fx.city({ size: 20 })` made a metre 0.013 units after the land had taken 0.045. No page could hold a lake above the sea or take a wall
away again. A flood ran past houses and did nothing.

## Decision
We will keep one rigid-body engine and our own water (ADR-0193) and let the parts meet through what they share on the scene, so that a page
writes less. A scene has one scale: a made-up city takes it, and `fx.world` hands the water its gravity by it. Water can be filled above the sea and walled, and what
`fx.world` holds fixed on its bed and out of it walls it until it breaks or moves. Deep, fast water brings down houses and trees by itself.

## Consequences
- A dam, a sea wall or a tank is a few lines: a ground, `fill`, fixed blocks.
- A made-up city in a scene with a scale of its own is 200 to 1500 m across, not always 1500.
- A fixed thing that should let water under it must not reach the bed along its length; a thing turned far from upright walls as the box round it.
- A wall walls at any height: water does not yet go over a thing, so a sea wall of 1 m stops a wave of 10 m.
- Each shape of a thing walls by itself; a tank made as one mesh of one shape would be a solid block.
- Water does not yet push on a fixed thing hard enough to break it: the page lets the breach go.
- A flood takes the pieces of what it brings down, so they are not simulated.
- Water in a scene without `fx.world` still falls at 9.8 units whatever the scale: made real, the waves of city floods came about five times later than their pages were written for.
- A saved page that draws its own lake is unchanged until it is built again.

## Alternatives considered
- **A different physics engine or a fluid solver for everything**: the failures were in how parts met, not in either engine, and a new dependency needs the owner's approval.
- **Teaching pages to set gravity and water themselves**: the saved pages show a model does not keep two parts consistent.

## Links
- SPEC-003 2.185.
