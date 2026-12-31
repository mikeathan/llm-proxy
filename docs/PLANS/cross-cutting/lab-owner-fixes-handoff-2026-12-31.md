---
title: "Handoff: the Lab, the owner's faults after the one engine"
status: partial
created: 2026-12-31
last_updated: 2026-12-31
specs: [SPEC-003]
subsystems: [admin-ui]
---

# Handoff: the Lab, the owner's faults after the one engine

**Status:** partial. Pull request #588 is merged. What followed it (SPEC-003 2.204: water, towns, smoke, relief, laws over generated scenes) is uncommitted in the worktree of branch
`worktree-bridge-cse_01LKRSuMKxoPMG5NQMrb9PfA`, waiting for the owner's word on a commit and a pull request.

## Checks

The results of the last run are in the final report of the session. The phone pictures and the 4x slowed processor were a desktop's browser with its own graphics card. Not run: a real phone, Safari, a scene a model writes with the new prompt.

## Left, in order

1. Owner: approve the commit and the pull request (with the rebuilt `frontend_dist/index.html`), merge, deploy. Until then the live scenes run the engine as it was.
2. Owner: build the tsunami, dam, volcano and bomb scenes again and look at them on a phone.
3. Known limits: people and animals have no knees, four-legged ones do not lean with a slope, and herds do not move together; grass burns slower than forest, the reverse of real; no tree line on mountains; leaves smear and rock is
   blurred close up; metal is black on the moon, where only the ground could be mirrored in it; rain leaves a blue sky blue; a city's cars and people cost about 4 ms a frame; a thing on a pitched city roof rests on the box of the house; smoke passes a page's walls;
   a wall with a window cut in it breaks as a whole; snow has no depth on roofs; the library's houses do not turn flowing water aside;
   rubble of broken houses is drawn as single meshes; island roads are jagged on steep ground close up; a long, low tsunami (the saved scene asks 12 m over 1,150 m) shows only as a rise until the shore; houses a page built raise no dust; the photo
   grain is only on surfaces and the city; a camera a page puts inside a thicket sees leaves.
4. The laws without a test, under Remaining Work in [the plan](lab-one-engine.md).

First file to open: `frontend/src/__TESTS__/lab/laws/town.test.ts`, then `frontend/src/__TESTS__/helpers/labScenes.ts`, which makes the scenes.
