---
id: ADR-0202
title: A beam of light and lightning are the library's, and lightning never flashes fast
status: proposed
date: 2026-12-27
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0202: A beam of light and lightning are the library's, and lightning never flashes fast

## Context
The lighthouse of the owner wrote both by hand: a beam of nested cones with hard edges, and lightning that once stopped the page.

## Decision
1. **`fx.beam`** is a cone of light that is added up along each ray, so it has no edge and can be stood in. Rain, snow and dust make it stronger.
2. **`lightning` of `fx.weather`** gives bolts with side arms, a flash that lights the scene and the clouds, and uneven times; `strike` is one bolt now.
3. **A bolt is never followed by another within 1.2 real seconds**, also when a page asks for one or the scene is played faster, and one has two strokes, so that nothing flashes more than three times a second. Whoever asked the system for less motion gets one soft stroke.

## Consequences
- A page cannot ask for faster flashes.
- A beam is not stopped by what stands in it; only its light on things is, for at most three beams.

## Alternatives considered
- **True light in fog, with shadows**: several times the cost of the whole picture.
- **Rules for the builder only**: a page that draws its own flashes cannot be held to a safe pace.

## Links
- Plan: [`lab-improvements.md`](../PLANS/cross-cutting/lab-improvements.md); extends ADR-0188. Extends ADR-0193. Code: `frontend/src/lab/sky/beam.ts`, `frontend/src/lab/sky/lightning.ts`.
