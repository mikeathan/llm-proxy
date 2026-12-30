---
title: "Handoff: a look over the Lab's scenes"
status: partial
created: 2026-12-29
last_updated: 2026-12-30
specs: [SPEC-003]
subsystems: [admin-ui]
---

# Handoff: a look over the Lab's scenes

**Request:** find and fix what is wrong in the Lab's scenes and make weather, water, land, cities, forests, people, animals, sand and snow more real, fast enough
for a desktop and a phone.

**Branch:** `worktree-bridge-cse_01LKRSuNcbhcuK6RLi1T5js6`, pushed with a pull request against `main`; not merged. **Built:** SPEC-003 2.192.

**First step:** open the pull request, then saved experiments and the four new examples in the Lab.

**Checks run** (backend sources unchanged, so no Go tests)
- On the final sources (2026-12-30): `npm test` (6423), `npm run build`, `./scripts/check-agent-harness.sh`: pass.
- Lab browser specs, port of their own, 4 workers: 132 passed, 10 skipped, 4 failed, all 4 passing alone. The non-Lab browser specs last ran before the
  speed readout and the phone start (nothing outside the Lab changed since).
- Pictures of fixed-seed scenes on a desktop graphics card and in phone emulation: no shader or page errors.
- Physics, in scenes of its own: a stack of 12 stands, balls rest on the drawn mountains, crates float and drift down the river. One fault found and
  fixed: the solid ground ended at 1.5 sizes while the land was drawn on.

**Left**
1. The owner: on the phone, open heavy experiments (forest, river, sea, city), switch on View tools → Inspect → Speed, turn the view, and note the two
   numbers. Under about 30 pictures a second, or sharpness under 1.5, the next step is effect tiers: drop the extra cloud light, the sea beyond the square,
   sand ripples and the torn leaf edges before pixels go. Then merge.
2. Not tried: a real phone, Safari, a page a model writes, leaf shadows seen close up. Trees knocked over (`fell`, `wash`) were not seen in a picture.
3. Not built: shadows of clouds on the land, closer figures of people and animals.
4. The owner's call: a wide inland form (mountains at size 200) keeps 8-unit trees, so it reads small. Changing it changes the metre that pages scale by
   (`frontend/src/__TESTS__/lab/land.test.ts` expects the present one).
5. Seen and left, all there before: lava of the volcano form heaps broadly at `rate: 2`; an island's far roads read as grey strips in the air; the low-poly
   view leaves trees as they are.
6. Cost, triangles in thousands, old to new, taken before the last change to far crowns and phone trees, which raised phone forest to 281. Desktop: forest
   534 to 599, river 745 to 872, mountains 138 to 305, city 1554 to 1573. Phone emulation: forest 234 to 281, mountains 61 to about 140. If a phone stutters,
   lower `NEAR.trees` in `frontend/src/lab/land/plants.ts`.
7. `e2e/lab.visual.spec.ts` "lava runs down a hill" times out under load on the old code as on the new (old 7 of 16, new 4 of 16, run back to back).

**Trap:** `npm run test:visual` reuses whatever serves port 5199; run it on a port of your own when another worktree is serving.
