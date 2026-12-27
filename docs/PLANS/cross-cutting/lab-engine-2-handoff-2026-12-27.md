---
status: partial
date: 2026-12-27
last_reviewed: 2026-12-27
related_specs: [SPEC-003]
related_plans: [lab-engine-2]
related_adrs: [ADR-0207]
evidence: Owner, 2026-12-27 - the engine work of lab-engine-2, built and put up as a pull request.
---

# Handoff: the Lab's engine work

**State:** branch `claude/lab-view-tools-and-engine`, pushed, with a pull request against `main`; **not merged or deployed**. It holds the Lab's view tools, flicker and layout fixes (SPEC-003 2.182) and the engine work (2.183).

## Built
All steps of [`lab-engine-2.md`](lab-engine-2.md), and ships and vehicles with more detail.

## Checks, 2026-12-27
- `npm test`, `npm run build`, `go build ./... && go test ./...`, `go run ./tools/check-complexity/` (no new violations), `./scripts/check-agent-harness.sh`: pass.
- Visual suite: 1157 passed, 113 skipped, 2 failed (`lab-names`, its page did not name the new part; fixed). The lab specs were run again after that and after the shading fix.
- **Not** done: a real phone, a page written by a real model with the new calls, the cost of uploads for a water with no ground.

## Left, in order (each needs the owner)
1. Merge the pull request and deploy.
2. On a phone: the controls under the picture, sharpness while moving and at rest.
3. Ask a model for a scene with ships, and see that it calls `fx.ship` and `sea.float`.

## Traps
`docs/learnings/admin-ui.md`, the lines of 2026-12-27. A dev server started by hand keeps serving the old frame library: restart it after a change under `frontend/src/lab/`.

## Open first
The pull request, then `frontend/src/lab/shade.ts`.
