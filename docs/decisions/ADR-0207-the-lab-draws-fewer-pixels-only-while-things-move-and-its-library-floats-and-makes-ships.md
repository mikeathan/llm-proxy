---
id: ADR-0207
title: The Lab draws fewer pixels only while things move, and its library floats things and makes ships
status: proposed
date: 2026-12-27
subsystems: [admin-ui, mcp]
supersedes:
superseded_by:
---

# ADR-0207: The Lab draws fewer pixels only while things move, and its library floats things and makes ships

## Context
The owner asked on 2026-12-27 for the faults and suggestions of a review of the Lab's engine, with no loss of quality, and for a picture on a phone whose sharpness follows what the phone can do. Models build ships out of boxes by hand, which is where faces on one plane and stiff motion come from.

## Decision
We will draw with fewer pixels only while things move, and draw a resting picture at full sharpness, with contact shading where one such draw is quick. The library gets waves worked out on the graphics card, a call that floats any object with no physics engine, wakes, and a short fixed list of ships and vehicles.

## Consequences
- A picture that stops is drawn once more: at full sharpness, and shaded where one shaded draw took under 50 ms (7 to 10 ms for six ships on the graphics card of the owner's computer). A small device and a software renderer are not shaded.
- The clock of a frame stands still while its time is paused, and a browser's `finish()` does not wait: the guard is timed with the real clock and a point read back.
- The shading's reach is counted on the screen. A fixed one in world units shaded flat ground far off in a wide band, and open water and sails came out dark. A faint grain remains on the line where two faces meet. It is laid with a depth test against the picture just drawn; a stage that draws with `glow` leaves no such depth and gets no shading.
- Ships and vehicles are a part of the library a page gets only when it names one. Each is drawn as one mesh for each paint.
- Saved experiments get the sharpness and the fixes; they use the new calls only after a change by a model.
- Every new name is also in the list the build check holds (ADR-0204) and in the prompt.

## Alternatives considered
- **Always fewer pixels on a phone**: a loss of quality in what is looked at longest.
- **Floating only through `fx.world`**: 4 MB of engine for a boat that only rides the waves. It stays the way for things that collide.

## Links
- Plan: [`lab-engine-2.md`](../PLANS/cross-cutting/lab-engine-2.md)
