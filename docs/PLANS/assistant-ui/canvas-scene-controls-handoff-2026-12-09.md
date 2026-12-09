---
status: partial
date: 2026-12-09
last_reviewed: 2026-12-09
related_specs: [SPEC-003]
related_plans: []
---

# Handoff: 3D scene controls (zoom, reset, expand) and a smaller inline size

**Merged (checked 2026-12-09):** in #399 (`5804f2ad`, v0.191.0) and #402. The "not committed" status below is history. Item 3 is done; the phone pinch check and the inline-cap decision are still open.

**Status:** partial — built and checked on `main`'s working tree, **not committed, no branch, no PR**. What is left is a device check
(a real two-finger pinch on a phone) and the owner's call on the inline size.

## Branch and commit state

Uncommitted edits on `main` (verify with `git status`). `backend/internal/transport/http/frontend_dist/index.html` is rewritten by
`npm run build`; it is a build output and was left as the build wrote it. Merge order: nothing else depends on this.

## What is built

- **Zoom that does not trap the page** (`frontend/src/utils/canvas/liveScene.ts`): Ctrl/⌘ + wheel and a trackpad pinch zoom; a plain wheel inline
  scrolls the chat and shows a 1.5 s hint; `+`/`−` buttons; limits 0.25x to 3x of the framed distance. Two fingers dolly through OrbitControls.
- **Reset view** (back to the framed view, turning again where motion is allowed) and **auto-turn stops on any button press**, as on a touch.
- **Narrow views** (a phone held upright) are pulled back by `1.6 / aspect` (capped at 4) so the sides are not cut off.
- **Size** (`CanvasView.vue`): the inline stage caps its width (`30rem * 1040/650`), so the still and the live view keep one framing;
  **Expand** moves the stage to the body (`<Teleport :disabled>`, not remounted, so the live view and its context survive), full window, Escape or
  Close (alone, top-right, safe-area inset) leaves, focus returns to Expand, body scroll locked, `#app` made `inert`, `aria-modal`.
- **Controls**: Expand and Reset always; turn and zoom show on hover/focus where a pointer hovers, and in the expanded view; on a phone inline
  only Expand and Reset show. Buttons sit beside the `role="img"` frame, not in it, and are 44 px under `(pointer: coarse)`.
- Docs: ADR-0127 and `docs/learnings/admin-ui.md` (the 2026-12-09 zoom entry) amended.

## Checks run (all from `/home/mikeathan/dev/llm-proxy/frontend`)

`npm test` (462 files, 4218 tests pass), `npm run build` (lint + contrast gate pass), `npx playwright test` (full visual suite, all pass), the new
`e2e/assistant-canvas.visual.spec.ts` case (desktop and mobile viewport) and `e2e/assistant-canvas-touch.visual.spec.ts` (emulated touch device,
CDP two-finger pinch inline and expanded, 44 px targets, zoom limit holds), `./scripts/check-agent-harness.sh` (pass). Backend untouched, so no Go build.

## Not checked

- A **real iPhone/Android pinch**: Chromium's CDP touch is real evidence for Chromium only. Inline, `touch-action: pan-y` on iOS Safari is the
  doubtful case (a pinch might be taken by the browser). If it is, inline pinch can be dropped (the buttons are on hover-less devices only in the
  expanded view) or `touch-action: pan-y pinch-zoom` reconsidered.
- A scene that names a `background` over the expanded surface; a very wide desktop window expanded.

## Left, in order

1. Open the deployed conversation on a phone: pinch inline, Expand, pinch, Close. Needs the owner (a device).
2. Decide the inline cap (`30rem` in `.canvas-stage--scene`); a smaller cap is one number.
3. Commit/PR when happy (needs the owner's approval; the repo's rule is no git writes without it).

## Traps

`BaseButton icon-only` renders no slot; happy-dom's `WheelEvent` drops `ctrlKey`; read the offset before overwriting `camera.position`
(see the learnings entry). First command: `cd frontend && npx playwright test e2e/assistant-canvas-touch.visual.spec.ts --project=mobile`.
