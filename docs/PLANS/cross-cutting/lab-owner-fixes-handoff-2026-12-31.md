---
title: "Handoff: the Lab, the owner's faults after the one engine"
status: partial
created: 2026-12-31
last_updated: 2027-01-01
specs: [SPEC-003]
subsystems: [admin-ui]
---

# Handoff: the Lab, the owner's faults after the one engine

**Status:** partial. Pull request #588 is merged. On branch `worktree-bridge-cse_01LKRSuMKxoPMG5NQMrb9PfA`: SPEC-003 2.204, 2.205 (the known limits taken away) and 2.206 (water, roads,
collisions) are committed and pushed with the owner's word; their pull request into `main` waits to be merged.

## Checks

Run on the final code (2027-01-01): `npm test` 7,005 passed; `npm run build` passed; the Lab's browser specs (`e2e/lab`) 84 passed and 3 skipped on the desktop project, 73 passed and 14 skipped on the mobile one; the harness check passed.
Run before the last small fix in `land/road/routes.ts`, and not again: the backend's build, tests and complexity, and the browser specs outside the Lab. Not run: a real phone, Safari, a scene a model writes with the new prompt. The phone pictures were a desktop's browser with its own graphics card.

## Left, in order

1. Owner: merge the pull request; deploy. Until then the live scenes run the engine as it was.
2. Owner: build the tsunami, dam, volcano and bomb scenes again and look at them on a phone.
3. Known limits: a city's cars and people cost about 4 ms a frame; snow has no depth on roofs; a wall with a window cut in it breaks as a whole; rubble of broken houses is drawn as single meshes; on very steep small islands roads that run a few metres apart may still differ in height
   (none is lifted by more than 4 m); 5 of 42 village roads looked at meet no street; the houses of a made city's outermost ring, beyond its square, are drawn and not solid; smoke passes a page's walls; the photo grain is only on surfaces and the city; roads of a suburb fade near the camera; a thing on a pitched city roof rests on the box of the house; a wildfire's front runs at some 10 m/s,
   faster than most real ones, to keep the pace of a scene; water is held back by houses smaller than two of its squares and does not go round each.
4. The laws without a test, under Remaining Work in [the plan](lab-one-engine.md).

First file to open: `frontend/src/__TESTS__/lab/laws/town.test.ts`, then `frontend/src/__TESTS__/helpers/labScenes.ts`, which makes the scenes.
