---
status: partial
date: 2026-12-28
last_reviewed: 2026-12-28
related_specs: [SPEC-003]
related_plans: [lab-engine-2]
related_adrs: [ADR-0208, ADR-0207]
evidence: Owner, 2026-12-28 - controls take too much of a phone's screen; islands are tiny; falling into water looks and moves wrongly.
---

# Handoff: the Lab on a phone, splashes and shapes of land

**State:** branch `claude/lab-phone-and-land`, pushed, with a pull request against `main`; **not merged or deployed**. It replaces the handoff of the engine work, which is merged (#569) and deployed.

## Built
SPEC-003 2.184, ADR-0208. Not built: districts for cities (proposed to the owner, to be planned on its own).

## Checks, 2026-12-28
- `npm test`, `npm run build`, `go build ./... && go test ./...`, `go run ./tools/check-complexity/` (no new violations): pass.
- Visual suite, last run: 1161 passed, 115 skipped, none failed. `./scripts/check-agent-harness.sh`: pass.
- Looked at in screenshots on a desktop and an emulated phone: the folded controls, the splash, the ten forms and the patches.
- **Not** done: Safari (where the tools button was seen cut off; the fix is by reasoning, no WebKit here), a real phone, a page written by a real model with the new prompt. The tests of the first part (phone, splash, five sea forms) were written after its code. Speed on a phone is not measured.

## Left, in order (each needs the owner)
1. Merge the pull request and deploy.
2. In Safari: the tools button in the corner of a picture. On a phone: the button in the player's row, the inputs above it, the size of the picture.
3. Build the island experiments again, and see that the model uses `form`; ask for a scene with ships and see that it calls `fx.ship` and `sea.float`.

## Traps
`docs/learnings/admin-ui.md`, the lines of 2026-12-28. A dev server started by hand keeps serving the old frame library: restart it after a change under `frontend/src/lab/`.

## Open first
`frontend/src/lab/land/forms.ts`, then the prompt's lines on `fx.land` in `backend/internal/core/widgetsource/experiment.go`.
