---
id: ADR-0127
title: A scene on screen is live on a pooled WebGL context, and every other view is the still picture
status: accepted
date: 2026-12-09
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0127: A scene on screen is live on a pooled WebGL context, and every other view is the still picture

## Context
ADR-0124 drew a 3D scene once to a PNG with one shared three.js renderer and a turn button that drew another angle, and rejected a live context per scene
(a browser allows about 16). The owner found the picture hard to use: it could not be dragged, turned or animated, and a redraw per drag frame (rebuild every
mesh, encode a 1040x650 PNG) stutters on a phone and, kept in the picture cache, flushes every other canvas's picture.

## Decision
1. **A scene on screen is live** (`utils/canvas/liveScene.ts`): three.js with `OrbitControls` (mouse, touch, pen), a slow auto-turn until touched (off under
   `prefers-reduced-motion`), zoom that does not take the page (amended 2026-12-09: it was first off because a plain wheel would take the chat's scroll; now Ctrl/⌘ + wheel, a trackpad pinch, two fingers and the buttons zoom, and a plain wheel still scrolls the page, the way embedded maps do) and `touch-action: pan-y` (a vertical swipe still scrolls the page; expanded, the view owns every gesture).
2. **Contexts are pooled** (`utils/canvas/liveContexts.ts`): at most `SCENE_LIVE_MAX` (2) are ever made and then lent. A view that leaves the screen pauses and keeps its context;
   a view that needs one when none is free takes it from the view that has been off screen longest; a view that finds all in use on screen waits for a release;
   a lost context is dropped. One `end()` is the only exit of a view, and the owner (`useLiveScene`) shows the still again whenever it runs.
3. **The still stays the base.** Every scene is still drawn as a PNG by the shared renderer (ADR-0124): it is what shows before and after a live view, what a card, a file
   preview and the chat history draw without a context, and what a pin refers to (a pin keeps the source, not a picture). Download saves the live view as it is at the click.
4. **Drawing is on demand**: the loop runs while the scene spins or damps and stops when nothing moves; a reduced-motion drag draws once per change.
5. **Solids can move** (the scene contract, ADR-0125, gains `spin` and `orbit`): `spin` is `[x,y,z]` degrees per second about the solid's own axes (one number turns it about its vertical axis),
   `orbit` is degrees per second round the vertical axis through the origin; both are clamped to 360 and anything else is 0. `buildWorld` returns `pose(t)`, which sets every moving solid absolutely from its
   start (so the same time gives the same picture, and `pose(0)` is the still picture the PNG draws). The live loop advances time by at most 0.1 s a frame and only while it runs, so a view that left the screen resumes
   where it stopped. Under reduced motion nothing moves (the scene can still be dragged). A scene with motion of its own does not also auto-turn the camera: two motions are hard to follow. Framing counts an
   orbiting solid as its whole circle, so it never leaves the picture.

## Consequences
- The page never holds more than SCENE_LIVE_MAX live contexts plus the still renderer's one. A fourth scene is a still picture until one is free.
- A live view hides its still with `visibility: hidden`, so the layout does not move when it starts or ends.
- The two fields and their words cost 108 characters of the General profile: on an 8k window memory gets about 897 characters, down from 1005 (the margin for the fixed parts, 497, is still positive).
- The three.js controls move into the scene chunk (about 40 kB before gzip).

## Alternatives considered
- **A PNG per drag frame** — tried first; the cost above, and it flushed the picture cache.
- **A live context per scene** — the rejection in ADR-0124 stands; the pool is what makes live affordable.
- **Destroy the context when a scene scrolls away** — creating a context on every scroll past a scene is the expensive part; pausing is free.
- **Hand-written pointer handling** — OrbitControls already handles touch, pen, inertia and pointer capture.

## Links
- Amends ADR-0124 (decision 2: "No live context"); SPEC-006 changelog 2.114; learnings `docs/learnings/admin-ui.md`; pitfall 89; `e2e/assistant-canvas.visual.spec.ts`.
