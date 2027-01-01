---
id: ADR-0218
title: Marks over a Lab scene are out of sight until the owner switches them on
status: proposed
date: 2027-01-01
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0218: Marks over a Lab scene are out of sight until the owner switches them on

## Context
A bomb scene drew coloured rings on the ground for how far it reaches. The owner (2027-01-01): that "needs to either disappear completely or in the inputs have a toggle to show which is off by default", and any such feature of a scene is to be "off by default but toggled in inputs". The builder's prompt spoke against marks already, but the ready-made request asked for rings.

## Decision
1. **The engine puts marks away, not the page.** `frontend/src/lab/looks/marks.ts` finds what a page drew over its scene: flat rings lit by nothing and 30 m across or more, the helpers of three.js (grid, axes, arrow, boxes), and any object with `userData.mark = true`.
2. **The page round the frame offers "Show the marks over the scene"** among the inputs, off at first, once a scene has any, as it does for the camera (`LAB_CAMERA_FOLLOWS`).
3. Only a scene with a land, a city or a sky is one. An experiment made to explain starts with its marks shown.
4. The builder is told to write no switch of its own for them, and the ready-made request no longer asks for rings.

## Consequences
- Saved experiments get it without being built again.
- A mark made in another way (a line, a flat disc, a label) is seen unless the page names it with `userData.mark`.

## Alternatives considered
- **The prompt alone**: a request that asks for rings wins over it, and saved scenes keep them.
- **No marks at all**: the owner allows them behind a switch.

## Links
- Extends ADR-0200. SPEC-003 2.207.
