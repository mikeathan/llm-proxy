---
status: partial
date: 2026-12-25
last_reviewed: 2026-12-27
related_specs: [SPEC-003, SPEC-008]
constitution_references: [II.3, III.3]
related_plans: [lab-experiments]
evidence: Session of 2026-12-26 on the branch lab-categories; the checks named below were run on its working tree.
---

# Handoff: the Lab (2026-12-25)

**Status:** partial. L1 to L1d of [`lab-experiments.md`](lab-experiments.md) are merged (#545, #546, #547, #549). L1e (2026-12-26: categories, more examples, a filter, inputs that keep their values; ADR-0188, 21 to 24; better water, 25; cities real and invented by ADR-0192; low poly for any scene, 27) is built.

## State
- **2026-12-27, later (on `main`, not committed, not running):** the inputs that went missing, the wording of a fix, the browser's error in the log, Reload in a tab older than the server, and the small Free icon (SPEC-003 2.181). Run: Go tests, complexity, frontend unit tests, build, the browser suite; the owner's ocean scene, both versions, at both widths with software drawing. **Not run:** a build by a model with the new fix wording; a real phone; a real old tab against a replaced service. Once the service is replaced, the owner reloads once by hand (an older tab cannot tell), and the ocean scene's version 2 then has its inputs.
- **Newest (2026-12-27, branch `lab-camera-and-stages`, with a pull request, **not running**):** the camera, I1 to I6 and L2 of [`lab-improvements.md`](lab-improvements.md) (SPEC-003 2.180, ADR-0199 to ADR-0206). The rebuilt `frontend_dist/index.html` belongs to it.
  Run on the final code: all unit tests, the build, the browser suite at both widths (its tests of a city need more time while all run at once), and the 18 saved pages on the real graphics card. **Not run: any build by a model**, cloud or local, with the new prompt, with edits or with a picture; a real phone; Firefox and Safari.
- L1e and the three rounds after it are merged (#551, #554, #555, #556) and running since 2026-12-26.
- A frontend commit includes the rebuilt `backend/internal/transport/http/frontend_dist/index.html`.

- After L1e (2026-12-26, #554): the clear air of a city, `city.view`, `sky.change`, the ground at one's feet in a street, zoom up to what is pointed at (SPEC-003 2.167; `docs/learnings/admin-ui.md`). Looked at with software drawing only. **Not run:** a build by a model with the new rules. Try one with a blast, and one of something else (a sunset over the sea, a quiet street), and look whether the sky stays an ordinary day where nothing changes it.
- After L1e (2026-12-26, #555): `stage.onRestart`, 30 seconds to start, faster ready surfaces (SPEC-003 2.168). **Not run:** the owner's phone (Brave), where the tsunami scene did not start; open it there once the service is replaced.
- After that (2026-12-26, #556): cars that float, a flood that is seen, land just above the sea, the player above a phone's menu (SPEC-003 2.169). The owner's tsunami scene was played on the real graphics card at desktop and phone width. **Not run:** a real phone; a build by a model with the new line about cars.
  The owner's scene now floods to 36 m at the quay where 10 m was asked: ask for lower waves in that experiment.

- Now (2026-12-26, branch `lab-phone-room`, with a pull request): on a phone an open experiment has the whole screen, its player is one row, and Play stays in sight when the page itself is zoomed in (SPEC-003 2.170; ADR-0188, 31). In the same pull request: one physics for any scene, and weather (SPEC-003 2.171, ADR-0193, [`lab-physics.md`](lab-physics.md)). **Not run:** either in Brave on the phone; a page with `fx.world` written by a model.

- Then (2026-12-26, branch `lab-scenes`, with a pull request, **not running**): bare earth as a surface and no stop for an unknown one; craters, burnt ground, ruins and fires in a city; `stage.fly` and `stage.follow`; no stall when something hidden appears (SPEC-003 2.173 and 2.174). Left for the owner, once the service is replaced: open "A tsunami that hits an island" and press **Fix it** (its page uses `fx.box` as a mesh; not before, or only the old error is sent), and have the meteor scene changed or built again, as a saved page keeps its own disc and camera. A review of the whole library followed (rain that began froze the picture for 583 ms; numbers left out that spoilt a sea or a city; zooming while the camera follows; low poly in a scene with weather). **Not run:** a build by a model with the new rules; a real phone.
- In the same pull request: the land to the horizon, suburbs and villages, people and animals, light from the sky, and cities with more detail (SPEC-003 2.175; ADR-0195, ADR-0196). Saved scenes with a city get it by themselves; others when they are built again. **Not run:** a scene written by a model with the new rules; a real phone.

## Checks
- Run: all Go tests, complexity, frontend unit tests, the build, the harness check, and all browser specs at desktop and phone width.
- Six pages written by the owner's cloud model through the Lab's own prompt and played on the real graphics card: waves in a house and tokens to transformer (twice each, the second with better rules), a volcano, a tsunami.
- Cities drawn on the real graphics card from the real map, found by name: City of London, Manhattan, Paris, Prague; three invented styles, a blast, night, street level, a flood, low poly.
- **Not run:** a page with `fx.city` written by a model, real cities through the running service (Places' own routes were mocked in the browser tests), the last wording of the rules for an explanation (`docs/learnings/mcp.md`, 2026-12-26), the category Code with a model, a build through the whole service, Firefox, Safari, a real phone.

## Left, in order
0. **The improvements of 2026-12-27.** Merge the pull request and replace the service. Then by the owner's model: "Waves in a house" (does it use `stage2d` and `inputs`?), a solar system (`fx.space`), a lighthouse in a storm (`fx.beam`, lightning), a small change of one of them (is it answered with edits, and do they fit?), and a change with *Show the model the picture* on. The builder's lines are in `widgetsource/experiment.go`.
1. Merge the pull request (phone and physics), replace the service, and try both on the phone in Brave. A build that runs when the service is replaced is lost (it can be tried again).
2. A build with a city by the owner's model, for example "a nuclear bomb hits London" and "a storm over an old town": look whether it uses `fx.city` well, and tighten its lines in `widgetsource/experiment.go` if not.
3. The tsunami the owner saw keeps its own mistakes (houses that let water through, spray on the hill, a restart at 46 s) until it is built again; the water under it is the new one.
4. The owner says whether the terminal (the build log) may show the thinking too, which is most of a long build. It shows the steps and the code.
5. The owner makes ADR-0188 `accepted`. Then L3 and L4 of the plan, each with a design and the owner's word first.
6. **Physics**: what is left is in [`lab-physics.md`](lab-physics.md), above all three pages by the owner's model, one of which must come without `fx.world`.
7. **Backgrounds**: built (ADR-0195). Left: build two scenes with the owner's model, one in the open ("sheep on a hill above the sea") and one explanation, and look whether the first uses `fx.land` and `fx.life` and the second neither.
8. **Thick liquids and hot things** (2026-12-27, ADR-0197 proposed, SPEC-003 2.176): built and looked at with pages written by hand, among them honey poured from a height, a mudslide that carries boxes, and lava in a city. **Not run:** a scene written by a model with the new rules; a real phone. Once the service is replaced, have the owner's volcano built again, and one other, such as "chocolate poured over a cake", and look whether they use `fx.liquid`, bursts and a wind with a direction.
9. **What goes off** (2026-12-27, ADR-0198 proposed, SPEC-003 2.177; branch `lab-burst`, with a pull request): the owner's volcano was built again and used `fx.liquid`, but its eruption could not be seen. `fx.burst` is built and was looked at in a copy of that page, a geyser, a street and a stack of crates. **Not run:** a scene written by a model with the new rules; a real phone. Once the service is replaced, have the volcano built again (its saved page has an eruption of its own making), and one other, such as "a geyser in a valley", and look whether they use `fx.burst`.
10. **Code that draws, tokens by model, the lighthouse** (2026-12-27, SPEC-003 2.178, ADR-0188 35 to 38): built on the branch `lab-code-pictures`, with a pull request; the running service does not have it. Once it is replaced: open the lighthouse again (its saved page then has its lightning, with no new build), ask again for the fractal under Code and look whether the model uses `picture` and `slider`, and look at the table of models on the Lab's start page. **Not run:** any build by a model with the new prompt; a real provider's count through this path; a real phone.

## Traps
- A dev server on port 5199 is reused by the browser tests, also one of another session, and it keeps the frame's library it built first: a change in `frontend/src/lab/` is then not what is tested. Run the tests on a port of your own.
- A model cannot see what it draws: read its thinking and look at the picture before a rule is called good.
- Nothing watches the thinking for a loop: `chat.Completer.Watch` sees the answer only. A model that thinks in circles ends at the time or token limit; only the first question of a build under Code ends sooner, at 60,000 characters (ADR-0188, 36).
- A new way for a page to move by itself must follow `frontend/src/lab/page/clock.ts`, or the player will not hold it.
- A name in the builder's prompt must exist in `frontend/src/lab/`; `library.test.ts` holds some of them.
- A new name of the library goes into `backend/internal/core/widgetsource/library.json`, or `frontend/e2e/lab-names.visual.spec.ts` fails.
- One build at a time holds for the Lab, widgets and scripts together.

First file to open: `backend/internal/core/widgetsource/purpose.go`, then `frontend/src/lab/city.ts`.
