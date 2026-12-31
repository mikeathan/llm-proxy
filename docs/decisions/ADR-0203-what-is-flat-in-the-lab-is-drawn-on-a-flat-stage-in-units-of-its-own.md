---
id: ADR-0203
title: What is flat in the Lab is drawn on a flat stage, in units of its own
status: proposed
date: 2026-12-27
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0203: What is flat in the Lab is drawn on a flat stage, in units of its own

## Context
Explanations are to be flat, and got a bare canvas. Both saved ones (1,021 and 1,402 lines) wrote their own pixel ratio, resizing, axes, legend, labels, picking and theme colours, and neither could be started again.

## Decision
1. **`stage2d`** draws in the page's units with y up: lines, curves, arrows, words, labels that find room, heat maps that measure their own scale, and things to drag. It has axes, a legend, zoom, the theme's colours and the player.
2. **`plot2d`** is a graph over time that finds its scale.
3. **It is ours, on the canvas of the browser**, with no new dependency.
4. **The builder uses it for whatever is explained, measured or drawn flat**, and the 3D stage only where depth itself is the matter.

## Consequences
- The drawing is run again for each picture, so a page keeps its state apart from its drawing. That is also what makes it start again and answer an input while it stands still.
- `g.ctx` is the way out for what the pen cannot do.

## Alternatives considered
- **A chart library**: made for charts, not for a house in section or a wave; and hundreds of KB for each frame.
- **SVG**: slow for a field of 10,000 cells that moves.
- **The 3D stage seen flat**: heavy, and no axes, labels or fields.

## Links
- Plan: [`lab-improvements.md`](../PLANS/cross-cutting/lab-improvements.md); extends ADR-0188. Code: `frontend/src/lab/flat/flat.ts`, `frontend/src/lab/flat/`.
