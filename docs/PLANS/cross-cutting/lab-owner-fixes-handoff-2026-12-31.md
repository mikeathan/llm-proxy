---
title: "Handoff: the Lab, the owner's faults after the one engine"
status: partial
created: 2026-12-31
last_updated: 2026-12-31
specs: [SPEC-003]
subsystems: [admin-ui]
---

# Handoff: the Lab, the owner's faults after the one engine

**Status:** partial. Both rounds of reports are fixed in the engine (SPEC-003 2.201 and 2.202), in a pull request from branch `lab-owner-fixes`, not merged. `frontend_dist/index.html` is rebuilt and belongs in the commit.

## Checks

Run: `npm test`, `npm run build`, the seven saved scenes, `./scripts/check-agent-harness.sh`. The full visual suite: see the final report of the session.
Not run: a real phone, Safari, a frame-time comparison (also with the photo grain), a scene a model writes anew.

## Left, in order

1. Owner: merge the pull request, then deploy.
2. Owner: look at the saved scenes on a phone. New per-picture work: the water's wave and surf code, the sea's distance to land, dust, longer road meshes.
3. Known limits: close up, island roads are jagged on steep ground; some roads run straight to the edge; a calm coast is still cut along the land's triangles;
   a tsunami shows as a foaming rise at the shore, not a wall of water out at sea; houses a page built itself raise no dust when knocked down; the photo grain on city walls is subtle and only surfaces and the city have it (open country, country roads, village houses and rubble do not); the side gaps beside the viewer were reproduced only with a made-up width limit, not as the owner saw them;
   houses inside a crater are gone at once; the saved dam's crest is only about 2 units over its valley floor, so a lake it holds gives a small flood.

First file to open: `frontend/src/lab/water/looks.ts` for the water, `frontend/src/lab/city/collapse.ts` for the collapse.
