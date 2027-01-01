---
title: "Handoff: the Lab, the owner's faults after the one engine"
status: partial
created: 2026-12-31
last_updated: 2027-01-01
specs: [SPEC-003]
subsystems: [admin-ui]
---

# Handoff: the Lab, the owner's faults after the one engine

**Status:** partial. Pull requests #588 to #592 are merged. SPEC-003 2.210 (a great wave is a swell, white only where it breaks or strikes; ADR-0221) is built on branch `worktree-bridge-cse_01LKRSuNPvhztwSZziQnjf9u`, with a pull request to `main`. Run on the final code: `npm test` 7,038 passed; `npm run build`; the Lab browser specs, 157 passed, 17 skipped. Not run: the other browser specs, a real phone. Next, agreed with the owner (2027-01-01): a shallow shelf by the shore that a scene asks for and that is never there only because there is water, and finer squares of water, so that the front of a wave can be short and steep.

## Checks

Run on the final code (2027-01-01): `npm test` 7,027 passed; `npm run build` passed; the whole browser suite, 1,191 passed, 125 skipped, none failed; `go build`, `go test ./...`, the complexity check and the harness check passed. The owner's saved tsunami and dam scenes were run with the new engine and looked at.
Not run: a real phone, Safari, a scene a model writes with the new prompt.

## Left, in order

1. Owner: merge the pull request of 2.210 and deploy. Until then the live scenes run the engine as it was.
2. Owner: the saved volcano island stops with "matMatBarrel is not defined": press "Fix it" in the Lab. A check in the builder for names that are nowhere declared (`backend/internal/core/widgetsource/script.go`) is proposed and not built; it waits for the owner's yes.
3. Known limits: a city's cars and people cost about 4 ms a frame; snow has no depth on roofs; a wall with a window cut in it breaks as a whole; rubble of broken houses is drawn as single meshes; on very steep small islands roads that run a few metres apart may still differ in height
   (none is lifted by more than 4 m); 5 of 42 village roads looked at meet no street; the houses of a made city's outermost ring, beyond its square, are drawn and not solid; smoke passes a page's walls; the photo grain is only on surfaces and the city; roads of a suburb fade near the camera; a thing on a pitched city roof rests on the box of the house; a wildfire's front runs at some 10 m/s,
   faster than most real ones, to keep the pace of a scene; round a house smaller than two of its squares water goes by the share of each side left open, and the eddies round its corners are not worked out; circles a page draws as lines, flat discs or hoops are not known for marks.
4. The laws without a test, under Remaining Work in [the plan](lab-one-engine.md).

First file to open: `frontend/src/lab/water/flow/breaking.ts`, `water/bore.ts` and `narrows.ts` for the water, `frontend/src/lab/camera/hold.ts` for the camera, `frontend/src/lab/looks/marks.ts` for the marks.
