---
title: "The Lab: much wreckage at once stays quick"
status: proposed
date: 2027-01-02
related_specs: [SPEC-003]
related_adrs: [ADR-0193, ADR-0217, ADR-0227]
subsystems: [admin-ui]
evidence: Measured 2027-01-02 on a desktop with an integrated graphics chip, in the scene "Tsunami over a shallow reef".
---

# The Lab: much wreckage at once stays quick

**Status:** proposed. The owner put it off on 2027-01-02: other work comes first, and this is done if it is needed.

## Problem

A wave of 25 m holds about 60 pictures a second and one of 45 m holds 45 to 56, but one of 100 m, the top of the slider, falls to 17 to 27.

| For each picture, at the strike of 100 m | Time |
|---|---|
| Physics world | 32 to 37 ms |
| Water | 14 to 16 ms (8 ms in a calm sea) |
| Drawing, on the processor | 4 to 6 ms |

- Some 520 to 630 things are in the world, 320 to 440 of them broken pieces. They press on each other: contacts between pieces are four to five times those with the ground.
- The water takes more steps for a picture the deeper it is (`frontend/src/lab/water/water.ts`, `COURANT`).
- It feeds itself: a slow picture has more steps of 1/60 s to make up. Compare by the step, not by the picture.

## Tried, and not taken

- No look ahead for fast pieces in the water: next to no gain.
- Pieces afloat that do not meet each other: about 15% less for each step, from single runs. They come to lie in each other and may be thrown apart when the water leaves. It must also keep what `clearing` in `frontend/src/lab/physics/world.ts` sets.
- A coarser ground (10 cm instead of 3 cm): no difference.

## Phases

Each holds for every scene and never goes by a scene's name. Measure after each, and stop when 100 m holds 40 pictures a second.

1. **A test bench.** A browser probe that gives the time for each step of the physics at 25, 45 and 100 m, three runs each. *Accept:* runs of one height differ by less than 10%.
2. **Small pieces leave the engine.** A small piece in a flood is handed to the wreckage that only floats (`frontend/src/lab/water/wreckage.ts`), which costs next to nothing. *Accept:* a third less time for each step at 100 m; nothing is seen to jump or vanish.
3. **A jam moves as one.** Pieces that press on each other and hardly move against each other are one body until something hits them or the water leaves. *Accept:* heaps come to rest on dry ground as before.
4. **Less exact far from the camera**, only if 2 and 3 are not enough. It makes what happens depend on where one looks, which ADR-0227 turned down: it needs the owner's yes and a new ADR. *Accept:* the same houses stand and fall from every camera place.

## Remaining Work

All of it. First step: phase 1.
