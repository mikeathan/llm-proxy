---
title: "Handoff: the Lab, the owner's faults after the one engine"
status: partial
created: 2026-12-31
last_updated: 2027-01-01
specs: [SPEC-003]
subsystems: [admin-ui]
---

# Handoff: the Lab, the owner's faults after the one engine

**Status:** partial. Pull requests #588 to #592 are merged. On branch `worktree-bridge-cse_01LKRSuNPvhztwSZziQnjf9u`, in pull request #593 to `main`: SPEC-003 2.210 (a great wave is a swell, white only where it breaks or strikes; ADR-0221) and 2.211 (finer squares of water, and waves of up to 500 m; ADR-0222).

## Checks

Run on the final code of 2.211 (2027-01-01): `npm test` 7,052 passed; `npm run build` passed; the Lab browser specs, 157 passed, 17 skipped; the harness check passed.
Not run: the browser specs outside the Lab, a real phone, Safari, a scene a model writes with the new prompt.

## Left, in order

1. Owner: approve and merge #593, then deploy. Until then the live scenes run the engine as it was.
2. **Build the shelf** (next section), agreed with the owner on 2027-01-01. Only once #593 is merged: on a clean branch from the updated `main`, with a pull request of its own.
3. Owner: the saved volcano island stops with "matMatBarrel is not defined": press "Fix it" in the Lab. A check in the builder for names that are nowhere declared (`backend/internal/core/widgetsource/script.go`) is proposed and not built; it waits for the owner's yes.
4. Known limits: a city's cars and people cost about 4 ms a frame; snow has no depth on roofs; a wall with a window cut in it breaks as a whole; rubble of broken houses is drawn as single meshes; on very steep small islands roads that run a few metres apart may still differ in height
   (none is lifted by more than 4 m); 5 of 42 village roads looked at meet no street; the houses of a made city's outermost ring, beyond its square, are drawn and not solid; smoke passes a page's walls; the photo grain is only on surfaces and the city; roads of a suburb fade near the camera; a thing on a pitched city roof rests on the box of the house; a wildfire's front runs at some 10 m/s,
   faster than most real ones, to keep the pace of a scene; round a house smaller than two of its squares water goes by the share of each side left open, and the eddies round its corners are not worked out; circles a page draws as lines, flat discs or hoops are not known for marks.
5. The laws without a test, under Remaining Work in [the plan](lab-one-engine.md).

## Next: a shelf by the shore that a scene asks for

Nothing of it is built. A shelf is a strip of shallow sea floor between the shore and the deep. Over it a wave slows, its back catches up with its front, and it gets higher and steeper, and may break far out. On a calm sea it is a wide band of light turquoise water.

**What the owner decided**

- It is there only where the request asks for it, in words such as a reef, a shelf, a lagoon, shallow water far out, or a wave that breaks far out. Water alone, a tropical island, or a tsunami however big, brings none.
- Where a scene asks for one, the coast decides where it lies: wide off beaches, narrow or missing under cliffs.
- **No values written into the engine for it.** How wide and how deep it is are settings of `fx.land`, and the scene takes them from the request.
- The Lab's ready-made requests are updated: two for the tsunami, one with a shelf and one without.

**Proposed shape of the setting** (a proposal: the owner has agreed to settings, not to these names)

- `shelf: { width, depth }` in `LabLandShaping` (`frontend/src/types/lab/land.ts`), both in the scene's units as `peak` is, so that "200 m wide and 15 m deep" can be passed on as it was said. Left out, or a width of 0: none, and the land is the same to the last digit as before.
- Clamp what is passed to what fits the square and the depth of the sea, and take what is no number as none. Such limits, and the curve from the shelf down to the deep, are named constants; they are not a choice of a shelf for the scene.
- How much of it lies under cliffs follows the `steep` noise that `ashore` already uses for them, so it needs no list of shores.

**Where**

1. `frontend/src/lab/land/forms.ts`: `shapedBy` reads the setting, and the sea side of `ashore` (the line `if (d < 0)`) lays the floor. `steep` is worked out below that line today, for land only. `ashore` also makes lakes, river banks and the islets: decide for each whether a shelf belongs there, and look at `atoll`, which has a reef of its own.
2. `backend/internal/core/widgetsource/experiment.go`, the lines on `fx.land`: say what `shelf` is, to take its numbers from the request, and **never to add one that was not asked for**. Say too that a big wave is made by its height.
3. `LAB_EXAMPLE_LIST` in `frontend/src/constants/lab.ts`: replace the one Tsunami by the two below. The numbers live in these requests and the sliders they ask for. Each has to fit `LAB_REQUEST_MAX`, and `LabBoard.component.test.ts` counts the examples shown.
4. Docs: a new ADR (the next free number; 0222 is the last on this branch), SPEC-003 and its changelog, the hub, this handoff.

**Drafts of the two requests**

- *Tsunami*: "A tsunami hits a great tropical island with mountains, bays, towns and fishing villages. The sea floor drops off steeply close to the shore, with no reef and no shallow shelf. The sea first draws back, then the wave comes in as a dark swell, breaks at the shore, floods the streets and fields, carries boats and wreckage inland and drains away. People run for high ground, birds take off, a stormy sky. Sliders for the wave's height from 1 to 100 metres, its length, the wind and the hour, and a button that sends one."
- *Tsunami over a shallow reef*: "A tsunami hits a great tropical island with mountains, bays, towns and fishing villages. Off its beaches lies a shallow shelf 600 metres wide and 20 metres deep, a band of light turquoise water, with the deep sea beyond it; under the cliffs there is hardly any. The sea first draws back, then the wave slows over the shelf, grows steeper and breaks far out, floods the streets and fields, carries boats and wreckage inland and drains away. People run for high ground, birds take off, a stormy sky. Sliders for the wave's height from 1 to 100 metres, its length, the wind and the hour, and a button that sends one."

The widths, depths and heights in the drafts are first guesses. Try them, and change them in the requests and not in the engine. The request of today says the wave "slows and grows as it nears the shore", which needs a shelf to be seen.

**Tests first**

- No `shelf`, or one of width 0: every form gives the land it gives today.
- Asked for: the floor off a beach is as deep and as wide as was asked; under a cliff it is narrower; at two sizes and two scales.
- What is no number, below 0 or wider than the sea gives a sound land.
- A wave over it is steeper at the shore than over the same coast without one, and nothing bounces (`__TESTS__/lab/water/settles.test.ts`).
- The prompt names the setting and the rule that it is not added unasked.

**To look at**: before and after in the same scene with `Math.random` seeded before the library loads, or each run has another island; the calm sea as well as the wave; waves of 15, 30 and 100 m; an island, a coast and an archipelago; a phone's squares. Show the owner the pictures. Then let a model build both requests once: the first must have no shelf, and the second the one asked for.

**Traps**

- `SHELF` in `relief.ts` and `water.ts` is something else: how deep the floor lies beyond the square. Give the new one another name, and do not change those two.
- Water is worked out in squares, of some 56 m on a phone in the owner's scene. A shelf narrower than about four of them is hardly felt by a wave; say so to the builder, and do not widen it unasked.
- A shelf slows a wave, so it takes longer to come: 17 m/s over 30 m of water, 76 over 586 m. Keep that in mind for the scene's pace.
- `squaresOf` (`water/flow/turns.ts`) goes by the deepest place, so a shelf does not change the number of squares.
- Whether a slider can change a shelf while a scene runs is not known: the land is made once. Look before promising one in a request.
- In the trial on the owner's scene the wave was only about a tenth higher and its face half as steep again. Its code was scratch work and is not kept.
- Saved experiments do not change: a shelf comes only with a new build.

First file to open for the shelf: `frontend/src/lab/land/forms.ts`. For the rest: `frontend/src/lab/water/flow/breaking.ts`, `water/bore.ts` and `narrows.ts` for the water, `frontend/src/lab/camera/hold.ts` for the camera, `frontend/src/lab/looks/marks.ts` for the marks.
