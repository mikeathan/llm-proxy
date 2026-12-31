---
title: "Handoff: the Lab, one engine for every scene"
status: partial
created: 2026-12-30
last_updated: 2026-12-31
specs: [SPEC-003]
subsystems: [admin-ui]
---

# Handoff: the Lab, one engine for every scene

**Status:** partial. Fixes for the owner's reports of 2026-12-30 are merged and deployed (#585). The dam, the people after a blast, phases 2 to 7 of the
one engine and what was left of them (shelter, craters and airless water, runoff, harmed houses and burnt trees) are built in #586, **not merged**.
What is left is in the plan's Remaining Work.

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

Older, still open: meteor ruin dim; flames small from far off; a camera can enter a building; snow has no depth on roofs; phone speed and Safari not
checked; saved pages keep their own logic (the forest's rain, the river page's view into a wood); `stage.onPress` and grabbing and throwing (ask first).
Not tried anywhere: a model-written page using `land.ignite`, a real place (map) struck by a blast.

## What is left, in order

1. Owner: look at it on a real phone and in Safari, and build one scene with a real model (the builder's prompt changed).
2. Owner: merge #586, then deploy. ADR-0215 is still "proposed": accept it or say what to change.
3. [Folder grouping](folder-grouping.md) phases 3 and 4, each a pull request of its own.

Large waves (#6) was a question only. Recommended if asked: let a new build offer a slider far past real values, with the library capping only what
breaks the picture or the solver (`lab/page/inputs.ts` holds a value to the page's own minimum and maximum today).

## Start here

The repo is public, and seven of the owner's scenes are in `frontend/e2e/fixtures/lab-scenes/` with their leave: put nothing there that says where or who
they are. Saved scenes are read with `GET /admin/api/lab/experiments/{id}/versions/{n}`; ask the owner before copying one in if it may describe their
home. 3D water is dropped (owner, 2026-12-30). The file to open first: `frontend/src/lab/field/field.ts`.

## Branch and checks

Branch `worktree-bridge-cse_01LKRSuNav1D6BAUszK2NDTb`, pushed, PR #586 (draft, not merged; `main` had nothing newer). A review of the whole branch on
2026-12-31 fixed shelter from walls, a page's growing `city.hit`, lightning and toy-world fires missing a page's houses, and a rebuilt city or land not
being flooded again, and moved the Lab's types into `types/lab/`. Run on the last code on 2026-12-31: `npm test` (6611 passed), `npm run build`,
`npm run test:visual` (1185 passed, 125 skipped; two earlier runs each had one failure under load: a dashboard drag this branch does not touch, and the
city tap test, which tapped one spot again and again and so could not pass once that house was down: it now tries other spots),
`go build ./...`, `go test ./...`, complexity, the harness check. No CI workflow runs Playwright.

**Traps:** Lab browser specs reuse whatever serves port 5199, so run one at a time, and do not edit source while they run (the dev server reloads). The
frame fakes `performance.now`: take the real one before the library loads when timing a scene. Without a graphics chip the Lab specs are about five times
slower and time out beside each other: rerun with `--workers=1`. The full-screen spec failed once under full load and not in 30 runs alone, nor in the
next full run.
