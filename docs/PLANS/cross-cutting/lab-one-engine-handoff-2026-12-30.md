---
title: "Handoff: the Lab, one engine for every scene"
status: partial
created: 2026-12-30
last_updated: 2026-12-30
specs: [SPEC-003]
subsystems: [admin-ui]
---

# Handoff: the Lab, one engine for every scene

**Status:** partial. Fixes for the owner's reports of 2026-12-30 are merged and deployed (#585). The dam, the people after a blast and phases 2 to 7
of the one engine are built in #586, **not merged**. What is left is in the plan's Remaining Work.

## What the owner asked (2026-12-30; keep every line until it is done)

- Whatever a prompt asks, physics, models, world, environment, vegetation, people, animals and effects work, and stay working: no fix that breaks
  something else, no patching scene by scene.
- One generic engine that behaves the same everywhere: no rules of the kind "when it is a blast do this, when it is a flood do that".
- Before the wave request: "one physics for every scene" (water stays, fire spreads, things break, snow and rain cover), with touch by the viewer.

| # | Report | State |
|---|--------|-------|
| 1 | Village roads float, cross houses and the gorge (river scene) | Built, seen in a browser |
| 2 | Single trees cannot be burnt; floating boxes cannot be burnt, pushed or broken; houses neither | Built, seen in a browser. A house cannot be pushed (it says so) |
| 3 | A quake leans every building | Built (`lab/city/shake.ts`), seen in a browser |
| 4 | Blue shapes along the shore before a wave | Built, seen in a browser |
| 5 | Flood water in a village looks too clear | Built: flooded land is silted; mud measured 0.83 on flooded cells of the tsunami page |
| 6 | Very large waves have no input | Question only; nothing built (below) |
| 7 | The dam has no water | Fixed in #586, seen on the saved scene; its buried village fixed too |
| 8 | After a nuclear blast, people and cars go about as on a sunny day | Fixed in #586, seen in a browser |

Older, still open: glowing windows in rubble; meteor ruin dim; flames small from far off; a camera can enter a building; phone speed and Safari not
checked; saved pages keep their own logic (the forest's rain, the river page's view into a wood); `stage.onPress` and grabbing and throwing (ask first).
Since #582 and #584 merged: deploy and look on a phone; not tried there or anywhere: a model-written page using `land.ignite`, a real place (map)
struck by a blast; burnt crowns stay dense; snow has no depth on roofs.

## Why one fix breaks another

1. **Events call systems by hand.** `strike.ts` `harm` calls the city, the land and the ruins; `city.ts` `hit` then calls cars, ground, trees, fire
   and people, unless the water says it is a flood; floods have their own path (`washaway.ts`), quakes and taps others. Every new event or kind of
   thing is another row of pairs, and a missed pair is a bug: #8, #2, "a blast must handle what a flood handles" (learnings, 2026-12-30).
2. **Living things have no lasting state of alarm.** `city/folk.ts` removes people within 0.85 of the radius hit, makes those out to 2.2 run for 9 s,
   then they stroll again; cars stop only where the blast is hard (`city/moving.ts` `strike`). `fx.life` animals flee only when a page calls
   `flee`; no blast or fire reaches them.
3. **One physics covers only `fx.world`'s things** (ADR-0193). City, land, water, plants, people and animals each keep their own state.
4. **Pages guess what the library does not say.** #7: the `valley` floor stands at `0.015 * size` (6.9 here) and `land.level` is null; the page
   assumed 0 and filled its lake to 5.4, under the ground. Probe: depth 0 everywhere from the first second, 128 dam walls registered. #3 was the
   same kind: a helper whose name and description invited a constant.
5. **Nothing tests what a model's page does.** Unit tests use made-up scenes; browser specs use hand-written pages. Faults show when the owner looks.

## Proposal (approved 2026-12-30; the design holds it in full)

1. **Rules that must hold, tested on saved pages, first.** Keep copies of the model's pages as fixtures, run them in a browser and assert: no script
   error; water where a page filled it; nobody calm inside a harm field; nothing drawn hanging in the air; no building leaning at rest. Each new
   report adds a rule. This is what stops a fix from silently breaking another scene, and it needs no redesign.
2. **One world state.** Events only write fields at places (pressure, heat, water and its speed, shaking); they name no system. Everything that can
   be affected registers once with what it can do (moves, breaks, burns, floats, lives) and reads the fields each step. A new event then reaches
   every kind, and a new kind meets every event. Lasting state (burnt, broken, alarmed) lives with the thing, and `onRestart` clears it in one place.
   Move one event at a time (blast first: it shows #8), keeping the rules of step 1 green.
3. **One ground truth for pages.** One scale set once; `land.floor` beside `land.level`; `sea.fill` by depth above the ground; helpers that do what
   their name says with a constant.

**Limit to tell the owner:** no engine makes every prompt work. A model writes the page and can ask for what is not there; the promise is that the
rules of step 1 hold for what the engine knows.

**Size:** several pull requests. Step 1 is one; step 2 one per event.

## Large waves (#6)

Recommended: let a new build offer a slider far past real values, with the library capping only what breaks the picture or the solver; for a saved
experiment, "Change" asks for the option. Today `lab/page/inputs.ts` holds a value to the page's own minimum and maximum. Not built.

## Start here

3D water is dropped (owner, 2026-12-30). Seven of the owner's scenes are in `frontend/e2e/fixtures/lab-scenes/` with their leave; the repo is public,
so put nothing there that says where or who they are. Next: the [plan](lab-one-engine.md)'s Remaining Work (items 3 and 5 need the owner, a real device or a real model;
the rest can be built), then [folder grouping](folder-grouping.md) phases 3 and 4.

The file to open first: `frontend/src/lab/field/field.ts`.

**Saved scenes** are read with `GET /admin/api/lab/experiments/{id}/versions/{n}`. Ask the owner before copying any into the repo if it may describe
their home (the Wi-Fi plan).

## Branch and checks

Branch `worktree-bridge-cse_01LKRSuNav1D6BAUszK2NDTb`, pushed, PR #586 (draft, not merged). Checks on the last commit are in the PR's
description. Not run there: the full `npm run test:visual` (only the Lab specs).

**Traps:** Lab browser specs reuse whatever serves port 5199, so run one at a time. The whole Lab suite at once failed 12 tests on `main` too
(2026-12-30, load past 60): compare with `main` or rerun with `--workers=1`. Known flaky: "a scene that is paused or still is hardly drawn",
"the picture is saved as a file", and a first run of "two versions stand beside each other". The frame fakes `performance.now`: take the real one
before the library loads when timing a scene.
