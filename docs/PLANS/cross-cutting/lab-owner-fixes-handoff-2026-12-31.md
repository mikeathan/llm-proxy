---
title: "Handoff: the Lab, the owner's faults after the one engine"
status: partial
created: 2026-12-31
last_updated: 2027-01-02
specs: [SPEC-003]
subsystems: [admin-ui]
---

# Handoff: the Lab, the owner's faults after the one engine

**Status:** partial. Pull requests #588 to #594 are merged and deployed (SPEC-003 up to 2.214). SPEC-003 2.215 (the Lab stays quick where a wave strikes, ADR-0227; houses that fell before the wave; creases and dark bars in the sea seen from above) is in one pull request to `main` from branch `worktree-bridge-cse_01LKRSuQ4tXhZWsFD2uAHdi9`.

## Checks

Run on the final code (2027-01-02): `npm test` 7,108 passed; `npm run build` passed; the Lab browser specs, 159 passed, 17 skipped; the harness check passed. No Go code changed. Looked at in a browser: the shallow reef scene with waves of 25, 45, 50 and 100 m from six places of the camera, the older tsunami scene, and the size of a phone with the processor slowed four times.
Not run: the browser specs outside the Lab, a real phone, Safari.

## Left, in order

1. Owner: merge the pull request for 2.215 and deploy.
2. Owner: play the tsunami over a shallow reef again on the real phone. It is engine work, so the saved scene needs no new build.
3. Owner: the saved volcano island stops with "matMatBarrel is not defined": press "Fix it" in the Lab. New builds are checked for such names (ADR-0226).
4. Known limits: a wave of 100 m still falls to 17 to 27 pictures a second at the strike, for some 500 pieces that press on each other ([plan](lab-much-wreckage.md), put off until needed); some trees and a few houses on a cliff go with water only at its foot (likely the radius in `floodedLand`, `water/washaway.ts`, not tested); a city's cars and people cost about 4 ms a frame; snow has no depth on roofs; a wall with a window cut in it breaks as a whole; rubble of broken houses is drawn as single meshes; on very steep small islands roads that run a few metres apart may still differ in height
   (none is lifted by more than 4 m); 5 of 42 village roads looked at meet no street; the houses of a made city's outermost ring, beyond its square, are drawn and not solid; smoke passes a page's walls; the photo grain is only on surfaces and the city; roads of a suburb fade near the camera; a thing on a pitched city roof rests on the box of the house; a wildfire's front runs at some 10 m/s,
   faster than most real ones, to keep the pace of a scene; round a house smaller than two of its squares water goes by the share of each side left open, and the eddies round its corners are not worked out; water does not press on a dam by its depth, so a page has to push what it lets go; the mud a flood leaves on a slope ends in steps the size of a square (a first try failed, see ADR-0223: it has to be painted on the ground itself); a shelf narrower than about four squares of the water is hardly felt by a wave; circles a page draws as lines, flat discs or hoops are not known for marks.
5. The laws without a test, under Remaining Work in [the plan](lab-one-engine.md).

First file to open: `frontend/src/lab/physics/around.ts` for the ground, `frontend/src/lab/water/flow/breaking.ts`, `water/bore.ts` and `narrows.ts` for the water, `frontend/src/lab/camera/hold.ts` for the camera, `frontend/src/lab/looks/marks.ts` for the marks.
