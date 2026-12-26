---
status: partial
date: 2026-12-25
last_reviewed: 2026-12-26
related_specs: [SPEC-003, SPEC-008]
constitution_references: [II.3, III.3]
related_plans: [lab-experiments]
evidence: Session of 2026-12-26 on the branch lab-categories; the checks named below were run on its working tree.
---

# Handoff: the Lab (2026-12-25)

**Status:** partial. L1 to L1d of [`lab-experiments.md`](lab-experiments.md) are merged (#545, #546, #547, #549). L1e (2026-12-26: categories, more examples, a filter, inputs that keep their values; ADR-0188, 21 to 24) and better water (25) are built.

## State
- L1e is in the worktree `../llm-proxy-lab-categories`, branch `lab-categories`, **not committed and not pushed**. The running service does not have it.
- A frontend commit includes the rebuilt `backend/internal/transport/http/frontend_dist/index.html`.

## Checks
- Run: all Go tests, complexity, frontend unit tests, the build, the harness check, and the Lab's browser specs at desktop and phone width.
- Six pages written by the owner's cloud model through the Lab's own prompt and played on the real graphics card: waves in a house and tokens to transformer (twice each, the second with better rules), a volcano, a tsunami.
- **Not run:** the last wording of the rules for an explanation (`docs/learnings/mcp.md`, 2026-12-26), the category Code with a model, a build through the whole service, the other browser specs, Firefox, Safari, a real phone.

## Left, in order
1. The owner looks at L1e, then commit, merge and replace the service. A build that runs when the service is replaced is lost (it can be tried again).
2. A better city (owner, 2026-12-26: the city of the bomb looks poor). The library has no city, so a model stacks plain boxes. Proposed: one `fx.city` with two sources, an invented city or a real place from the tiles of Around me. Both were tried outside
   the repo and look far better (measurements: `docs/learnings/places.md`, 2026-12-26). For a real place the page, not the frame, would read this service's own tiles and hand the shapes in one way; the model is told that a city is there and never where. That
   changes ADR-0159 (no data in), so it needs the owner's yes and an ADR, which also says what holds for a place near home in a browser that does not keep the frame closed (ADR-0160). The map's credit must be on the picture.
3. The tsunami the owner saw keeps its own mistakes (houses that let water through, spray on the hill, a restart at 46 s) until it is built again; the water under it is the new one.
4. The owner says whether the terminal (the build log) may show the thinking too, which is most of a long build. It shows the steps and the code.
5. The owner makes ADR-0188 `accepted`. Then L2 to L4 of the plan, each with a design and the owner's word first.

## Traps
- A dev server on port 5199 is reused by the browser tests, also one of another session, and it keeps the frame's library it built first: a change in `frontend/src/lab/` is then not what is tested. Run the tests on a port of your own.
- A model cannot see what it draws: read its thinking and look at the picture before a rule is called good.
- Nothing watches the thinking for a loop: `chat.Completer.Watch` sees the answer only. A model that thinks in circles ends at the time or token limit.
- A new way for a page to move by itself must follow `frontend/src/lab/clock.ts`, or the player will not hold it.
- A name in the builder's prompt must exist in `frontend/src/lab/`; `library.test.ts` holds some of them.
- One build at a time holds for the Lab, widgets and scripts together.

First file to open: `backend/internal/core/widgetsource/purpose.go`, then `frontend/src/lab/player.ts`.
