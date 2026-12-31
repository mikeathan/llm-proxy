---
id: ADR-0196
title: People and animals in the Lab are few plain bodies that move by themselves
status: accepted
date: 2026-12-26
subsystems: [admin-ui, mcp]
supersedes:
superseded_by:
---

# ADR-0196: People and animals in the Lab are few plain bodies that move by themselves

## Context
The owner asked for people and animals where a scene needs them, without weight (2026-12-26). Models built them from balls and cylinders, one mesh for each part, sliding without a step.

## Decision
We will keep the bodies in the library: `fx.life` gives a herd of one of ten kinds, drawn as one instanced mesh, whose legs and wings move in the shader. They walk, rest and graze by themselves on the land, and a page may send them along a way, make them flee or take them away. A city has its own people, near the camera only.

1. **Where they belong is the builder's to judge**, by the rule that a place has what it has in real life: none in space, in a diagram, or where nobody would be.
2. **The same start gives the same herd**, so that Start again and the player show the same.

## Consequences
- A herd costs one draw call, whatever its number.
- They have no faces and no gestures. A scene about one person needs a figure of its own.
- A new kind is a new body in `frontend/src/lab/life/bodies.ts` and a word in the builder's prompt; a test holds the two together.

## Alternatives considered
- **Skeletons with bones**: a draw call and a pose for each being.
- **Flat pictures that face the camera**: seen through from above and close by.

## Links
- Extends ADR-0195 and ADR-0188. Code: `frontend/src/lab/life/life.ts`, `frontend/src/lab/life/`, `frontend/src/lab/city/street/folk.ts`.
