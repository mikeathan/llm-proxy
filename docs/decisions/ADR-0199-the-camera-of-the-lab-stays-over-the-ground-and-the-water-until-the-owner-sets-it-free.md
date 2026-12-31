---
id: ADR-0199
title: The camera of the Lab stays over the ground and the water until the owner sets it free
status: proposed
date: 2026-12-27
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0199: The camera of the Lab stays over the ground and the water until the owner sets it free

## Context
The owner asked (2026-12-27) for camera controls that make it easier to get about in a scene, and that the camera "can't go below the ground or the sea", where a scene is seen to be a sheet. They then asked for a switch "to stop the camera collision and make it fly free wherever".

## Decision
1. **The stage holds the camera, not the controls.** Before each picture it is lifted just over what is under it, whatever moved it: the owner's hand, a flight, the page's own code, or a wave that comes by. It goes on looking at the same thing.
2. **The parts of the library say how high theirs is** (land, city, water, liquids). In a page that made its own ground, that is the widest level thing with the scene standing on it. A thing without a ground can be seen from below.
3. **Free**, under Move in the tools on the picture, lets go (the small icon beside the closed tools is gone, ADR-0188, 45). It is not a setting of the app or an input of the experiment: the frame keeps nothing, inputs are the experiment's own, and a second place would need the frame and the page to tell each other its state. Switched off again, a camera that is under the ground comes up as high as it was below, so that it has a view. `below: true` on the stage starts free, for a request about what lies under the ground or the water.
4. **More ways to get about**: the arrow keys or W, A, S and D walk over the ground, Q and E go down and up, Shift is faster; a double press goes to a place; a drag to shift takes hold of the ground; the standard views are gone to, not jumped to. All go by real time, so they work while the scene stands still.

## Consequences
- Saved experiments get all of it without being built again.
- Only the ground and the water hold the camera. It still goes through houses, trees and things: whoever zooms in on a room wants to get in.
- A page that listens to the same keys on its picture keeps them.

## Alternatives considered
- **Limits of the controls** (an angle, a least height): they know no hills or waves, and a flight or the page's own code goes round them.
- **Collision with every thing in the scene**: slow in a city, and the camera would stick in streets and rooms.
- **The physics of ADR-0193**: most scenes load none.

## Links
- Plan: [`lab-improvements.md`](../PLANS/cross-cutting/lab-improvements.md); extends ADR-0188. Code: `frontend/src/lab/camera/cameraFloor.ts`, `frontend/src/lab/camera/ownerMoves.ts`, `frontend/src/lab/stage/stageView.ts`.
