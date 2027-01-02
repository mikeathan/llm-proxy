---
id: ADR-0225
title: A Lab land has a shelf by its shore only where a scene asks for one
status: proposed
date: 2027-01-01
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0225: A Lab land has a shelf by its shore only where a scene asks for one

## Context
Off every Lab shore the sea floor falls to the deep within a few hundred metres. A shelf, a strip of shallow floor before the deep, makes a wave slow down, steepen and break far out, and shows as a wide band of light water. Real coasts have one or not. The owner decided that the engine must not choose it, nor hold any values for it.

## Decision
1. **A setting of `fx.land`, `shelf: { width, depth }`**, in the scene's units (`LabLandShaping`, `frontend/src/types/lab/land.ts`; `floorAt`, `frontend/src/lab/land/forms.ts`). Without both numbers above 0 the land is the same to the last digit as before.
2. **The coast decides where it lies**: as wide as asked off beaches, next to nothing under cliffs, by the same noise that raises those.
3. **The engine holds limits only, no size of its own**: at most 0.3 of the land's size wide, never deeper than the floor that is there, a slope down to the deep over half its width, and for an island an end before the edge of its square.
4. **The builder gives one only when the request asks for it in words**, and takes the numbers from there. Water, an island or a tsunami alone bring none.
5. **Two ready-made requests**, "Tsunami" (a steep drop, no shelf) and "Tsunami over a shallow reef" (600 m wide, 20 m deep). The numbers live in the request.

## Consequences
- On test coasts a shelf asked for as 200 or 600 m came out 203 and 609 m wide off beaches, and 0 to 16 m under cliffs. Over 600 by 20 m the front of a 15 m wave was 65% steeper, that of a 30 m wave 11%; a 100 m wave hardly feels a floor 20 m down.
- In the owner's tsunami scene a 15 m wave breaks white over the shelf where it came in unbroken without one.
- A shelf under about four squares of the water wide is hardly felt by a wave. On a phone that is some 220 m in that scene.
- It is made once with the land, so no slider changes it. `atoll` has a lagoon of its own and takes none. Saved experiments do not change.

## Alternatives considered
- **A shelf for every island or every tsunami**: the owner's rule is against it.
- **A named kind (`reef: true`) with a size in the engine**: a choice of values in the engine.

## Links
- SPEC-003 2.213. Tests: `frontend/src/__TESTS__/lab/land/shelf.test.ts`, `backend/internal/core/widgetsource/experiment_test.go`.
