---
title: "Handoff: the Lab, the owner's faults after the one engine"
status: partial
created: 2026-12-31
last_updated: 2026-12-31
specs: [SPEC-003]
subsystems: [admin-ui]
---

# Handoff: the Lab, the owner's faults after the one engine

**Status:** partial. The reports, a review of the whole engine and what it led to (SPEC-003 2.201 to 2.203, ADR-0217) are in pull request #588 from branch `lab-owner-fixes`, not merged.

## Checks

The results of the last run are in the final report of the session. The seven saved 3D scenes were run in Chromium at desktop and phone
size, the four with an event button through their event. Not run: a real phone, Safari, a scene a model writes anew.

## Left, in order

1. Owner: merge the pull request, then deploy.
2. Owner: look at the saved scenes on a phone and in Safari.
3. Known limits: a thing on a pitched city roof rests on the box of the house; the library's houses do not turn flowing water aside; smoke passes a page's walls; rubble of broken houses is drawn
   as single meshes; a wall that is no simple solid (with a window cut in it) breaks as a whole; close up, island roads are jagged on steep ground; a calm coast is cut along the land's triangles;
   a tsunami shows as a foaming rise at the shore, not a wall of water out at sea; houses a page built raise no dust; the photo grain is only on surfaces and the city; the saved dam holds a shallow lake.

First file to open: `frontend/src/lab/field/solids.ts` for what stands, `frontend/src/lab/physics/around.ts` and `walls.ts` for what loose things meet.
