---
status: partial
date: 2026-12-25
last_reviewed: 2026-12-25
related_specs: [SPEC-003, SPEC-008]
constitution_references: [II.3, III.3]
related_plans: [lab-experiments]
evidence: Session of 2026-12-25; the checks named below were run on the tree that was committed.
---

# Handoff: the Lab (2026-12-25)

**Status:** partial. L0 and L1 of [`lab-experiments.md`](lab-experiments.md) are built. That plan holds the design, the owner's answers and what comes next.

## State
- On branch `lab-experiments`, one commit over `7a581e95`, pushed, with a pull request open. Nothing else has to merge first. The running service does not have it.
- A frontend commit includes the rebuilt `backend/internal/transport/http/frontend_dist/index.html`.

## Checks
- Run: all Go tests, the race detector on the new packages, complexity, all frontend unit tests, the build, the harness check, and all browser specs.
- Tried by hand in Chrome on a separate copy of the service, with a stand-in model and with a cloud model.
- **Not run:** Firefox, Safari, a real phone, the examples' sliders, and the final prompt with a local model (its call may take 20 minutes, `experimentTimeout`).

## Left, in order
1. The owner reads ADR-0188 (its design changed after their yes), makes it `accepted`, reviews and merges the pull request, and replaces the service.
2. L2 to L4 of the plan. Each needs a design and the owner's word first.

## Traps
- After a change to `backend/internal/transport/http/widgetframe/`, run `UPDATE_GOLDEN=1 go test -run TestWidgetFrame ./internal/transport/http`, then the specs `widgets.visual` and `lab.visual`.
- One build at a time holds for the Lab, widgets and scripts together: two browsers that both build get a refusal.
- The rest is in `docs/learnings/mcp.md` and `docs/learnings/admin-ui.md`, 2026-12-25.

First file to open: `backend/internal/core/lab/service.go`.
