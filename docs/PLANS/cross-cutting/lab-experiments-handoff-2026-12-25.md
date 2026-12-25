---
status: partial
date: 2026-12-25
last_reviewed: 2026-12-25
related_specs: [SPEC-003, SPEC-008]
constitution_references: [II.3, III.3]
related_plans: [lab-experiments]
evidence: Session of 2026-12-25 (second); the checks named below were run on the tree that was committed.
---

# Handoff: the Lab (2026-12-25)

**Status:** partial. L1 of [`lab-experiments.md`](lab-experiments.md) is merged (#545). L1b (better pictures, Play, switches, effects, code) is built. That plan holds the design and what comes next.

## State
- L1b is on branch `lab-better-pictures`, from `f7e7e708`, pushed, with a pull request open. Nothing else has to merge first. The running service does not have it.
- A frontend commit includes the rebuilt `backend/internal/transport/http/frontend_dist/index.html`.

## Checks
- Run: all Go tests, complexity, all frontend unit tests, the build, the harness check, and the browser specs of the Lab, the widgets, the canvas and the boards.
- Pictures and speed: pages built through `/v1` with the builder's own prompt, drawn in Chrome on the real graphics card in a copy of the frame's policy.
- **Seen once:** one of 181 browser tests failed in a run beside the Go tests; its name was not kept, and 586 repeats under load passed.
- **Not run:** a refusal of the token limit by a real provider, a build through the real service with this code, the other browser specs, Firefox, Safari, a real phone, a local model, and a change to an experiment made before L1b.

## Left, in order
1. The owner tries it, says whether the pictures are good enough, merges the pull request and replaces the service.
2. The owner reads ADR-0188 with its amendment and makes it `accepted`.
3. L2 to L4 of the plan. Each needs a design and the owner's word first.

## Traps
- After a change to `backend/internal/transport/http/widgetframe/`, run `UPDATE_GOLDEN=1 go test -run TestWidgetFrame ./internal/transport/http`, then the specs `widgets.visual` and `lab.visual`.
- A name in the builder's prompt must exist in `frontend/src/lab/`; `library.test.ts` holds some of them.
- Speed measured in a test's browser is that of software drawing: see `docs/learnings/admin-ui.md`, 2026-12-25.
- One build at a time holds for the Lab, widgets and scripts together: two browsers that both build get a refusal.

First file to open: `frontend/src/lab/stage.ts`, then `backend/internal/core/widgetsource/experiment.go`.
