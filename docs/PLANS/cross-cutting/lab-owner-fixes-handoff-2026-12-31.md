---
title: "Handoff: the Lab, the owner's faults after the one engine"
status: partial
created: 2026-12-31
last_updated: 2027-01-01
specs: [SPEC-003]
subsystems: [admin-ui]
---

# Handoff: the Lab, the owner's faults after the one engine

**Status:** partial. Pull requests #588 to #593 are merged and deployed. One pull request to `main` from branch `worktree-bridge-cse_01LKRSuQLxRCZGRd8c7fdHJC` holds SPEC-003 2.212 (the owner's dam scene: a river under a flood, ADR-0223; a block that is let go, ADR-0224) and 2.213 (a shelf that a scene asks for, ADR-0225).

## Checks

Run on the final code (2027-01-01): `npm test` 7,099 passed; `npm run build` passed; the Lab browser specs, 159 passed, 17 skipped; `go test ./...` and the complexity check passed; the harness check passed. Looked at in a browser: the dam scene, the tsunami scene with and without a shelf, a coast and an archipelago, also at the size of a phone.
Not run: the browser specs outside the Lab, a real phone, Safari, a scene a model writes with the new prompt.

## Left, in order

1. Owner: merge and deploy. Until then the live scenes run the engine as it was.
2. Owner: after the deploy, build both ready-made tsunami requests once. The first must have no `shelf` in its code, the second the one it asks for (600 m by 20 m).
3. Owner: the saved volcano island stops with "matMatBarrel is not defined": press "Fix it" in the Lab. A check in the builder for names that are nowhere declared (`backend/internal/core/widgetsource/script.go`) is proposed and not built; it waits for the owner's yes.
4. Known limits: a city's cars and people cost about 4 ms a frame; snow has no depth on roofs; a wall with a window cut in it breaks as a whole; rubble of broken houses is drawn as single meshes; on very steep small islands roads that run a few metres apart may still differ in height
   (none is lifted by more than 4 m); 5 of 42 village roads looked at meet no street; the houses of a made city's outermost ring, beyond its square, are drawn and not solid; smoke passes a page's walls; the photo grain is only on surfaces and the city; roads of a suburb fade near the camera; a thing on a pitched city roof rests on the box of the house; a wildfire's front runs at some 10 m/s,
   faster than most real ones, to keep the pace of a scene; round a house smaller than two of its squares water goes by the share of each side left open, and the eddies round its corners are not worked out; water does not press on a dam by its depth, so a page has to push what it lets go; the mud a flood leaves on a slope ends in steps the size of a square (a first try failed, see ADR-0223: it has to be painted on the ground itself); a shelf narrower than about four squares of the water is hardly felt by a wave; circles a page draws as lines, flat discs or hoops are not known for marks.
5. The laws without a test, under Remaining Work in [the plan](lab-one-engine.md).

First file to open: `frontend/src/lab/water/flow/breaking.ts`, `water/bore.ts` and `narrows.ts` for the water, `frontend/src/lab/camera/hold.ts` for the camera, `frontend/src/lab/looks/marks.ts` for the marks.
