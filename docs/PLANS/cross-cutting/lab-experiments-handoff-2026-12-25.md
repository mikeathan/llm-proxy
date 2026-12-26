---
status: partial
date: 2026-12-25
last_reviewed: 2026-12-25
related_specs: [SPEC-003, SPEC-008]
constitution_references: [II.3, III.3]
related_plans: [lab-experiments]
evidence: Session of 2026-12-25 (third); the checks named below were run on the working tree.
---

# Handoff: the Lab (2026-12-25)

**Status:** partial. L1 (#545) and L1b (#546) of [`lab-experiments.md`](lab-experiments.md) are merged and run in the service. L1c (player, first picture, progress of a build with its code in a terminal, ready surfaces, CAD switches) is built. That plan holds the design and what comes next.

## State
- L1c is on the branch `lab-player-terminal-cad` with a pull request, not merged. The running service does not have it.
- A frontend commit includes the rebuilt `backend/internal/transport/http/frontend_dist/index.html`.

## Checks
- Run: all Go tests, complexity, all frontend unit tests, the build, the harness check and the browser specs. The owner's own page (a bomb over a town) was played on the real graphics card at 60 pictures a second, taken to 0:14 and back to 0:04, and Edges, Wireframe, X-ray, Section and Size each left its picture exactly as it was.
- The whole browser suite passed in one run (1060 passed, 108 skipped, none failed). Beside another worktree's run two phone specs had failed, and passed alone.
- **Not run:** a build by a model with the new prompt, Firefox, Safari, a real phone.

## Left, in order
1. Merge, replace the service, and the owner tries it. A build that runs when the service is replaced is lost (it can be tried again).
2. The owner says whether the terminal may show the thinking too, which is most of a long build. It shows the steps and the code.
3. The owner makes ADR-0188 `accepted`. Then L2 to L4 of the plan, each with a design and the owner's word first.

## Traps
- Nothing watches the thinking for a loop: `chat.Completer.Watch` sees the answer only. A model that thinks in circles ends at the time or token limit.
- A new way for a page to move by itself must follow `frontend/src/lab/clock.ts`, or the player will not hold it.
- A name in the builder's prompt must exist in `frontend/src/lab/`; `library.test.ts` holds some of them.
- One build at a time holds for the Lab, widgets and scripts together.

First file to open: `frontend/src/lab/player.ts`, then `frontend/src/composables/lab/usePlayer.ts`.
