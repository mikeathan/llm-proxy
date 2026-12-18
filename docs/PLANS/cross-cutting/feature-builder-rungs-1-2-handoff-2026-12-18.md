---
status: partial
date: 2026-12-18
last_reviewed: 2026-12-18
related_specs: [SPEC-003, SPEC-006, SPEC-008]
constitution_references: [I.5, II.3, III.6, V.2]
related_plans: [feature-builder-plugins.md, panels-rung1-threshold-alerts.md, panels-rung2-board-draft.md]
evidence: Built and gated 2026-12-18 on the branch below; nothing run live (no deployed service, no model run).
---

# Feature builder, rungs 1 and 2: handoff

**Branch** `docs/r1-scripted-source-direction`, cut from `main`, committed, **not pushed**. Commits, oldest first: `df76fe5f` and `ebf4fea9` (plans), `9adf6f84` (`disk_usage`), `6d29fa79`, `2c5dbbdc` (percent-move line), `a179656a` (Machine port), `79bbdea9` (`propose_watch`), `c4bf74b3` (`propose_board`), `15b9afa1` (this handoff and the D0 design), `4afbf0fb` (board card: opens the new board, finishes after a reload) and `e4f73000` (review fixes: parallel dry runs, saved-panel bound, match by pieces). The commits that changed the frontend carry the rebuilt `frontend_dist/index.html`: `2c5dbbdc`, `a179656a`, `79bbdea9`, `c4bf74b3`, `4afbf0fb` and `e4f73000`; the docs-only commits and `9adf6f84` (no frontend change) do not.

## What is built

- **Rung 1** ([plan](panels-rung1-threshold-alerts.md)): `disk_usage` (attended chat only); the `moves` line on value watches; a `Machine` port and watches on this computer (`@core`); `propose_watch` with its chat card and a "Watching this computer" list.
- **Rung 2** ([plan](panels-rung2-board-draft.md)): `propose_board` and the `board_draft` card (up to 6 panels, in up to 4 sections; saves each panel, then one layout; the first save asks for the passphrase, saving a panel being a step-up route). A retry after a reload takes a panel already saved with the same id, title and pieces; dry runs go three at a time under one 90 s deadline (the core's tool timeout is 2 minutes) and one refusal lists every panel that failed; a board that would pass the 24-panel save limit is refused when drafted.
- **D0 design** for rung 3: [`docs/audits/2026-12-18-scripted-source-eval-design.md`](../../audits/2026-12-18-scripted-source-eval-design.md). Design only.

## Checks run (all on the final tree of each commit unless noted)

Backend `go build`, `go test ./...`, `go run ./tools/check-complexity/`; `stacks/sdk` and `stacks/agents` `GOWORK=off go vet` and `go test`; frontend `npm test`, `npm run build`, `npm run test:visual`; `./scripts/check-agent-harness.sh`. All pass except one visual test: `e2e/activity.visual.spec.ts` on mobile (the filter row sits differently from its snapshot). The snapshot predates the page's last change (#470); The same test **fails on `main`** (run from an export of `main`, 2026-12-18), so it is `main`'s own stale snapshot, not this branch's; it was not updated.

## Not run (needs the owner or a live service)

1. A disk or memory watch actually firing through the running service, and a message arriving.
2. `propose_watch` and `propose_board` with the local model. Both are dynamic tools and are dropped on an 8192-token window: the local model needs a window of **at least 16k** (not measured).
3. Adding a real board from the card against the live Agents stack (the partial-failure path is covered by a fake only), and that a retry after a reload really matches the saved panels (it compares the pieces as JSON text, which holds only while the server keeps the draft's key order).
4. `scripts/check-sandbox-under-unit.sh` (nothing here changes the sandbox).

## Proposed, in force when the owner merges

- ADR-0118 amendment: the `Machine` port and the `machine` core read.
- ADR-0110 amendment: `propose_watch`, `moves`, and watches on `@core`.
- ADR-0097 amendment: `propose_board`.

## Left, in order

1. Owner: read the three amendments; merge the branch (or ask for changes).
2. Owner: the live checks above; if the local model is too weak at `propose_board`, say so and nothing is lost (the panel path is unchanged).
3. Optional: a version check on `PUT /admin/api/dashboard` (a stale tab can overwrite another tab's edit; every layout writer has this, rung 2 adds one more). Not started.
4. Rung 3 and rung 4 and Tier D: **not approved**. D0 runs only when the owner decides on a model and a bar.

## Traps

- The Agents stack and the SDK are their own Go modules: run `GOWORK=off go test ./...` in `stacks/agents` and `stacks/sdk` as well as in `backend/`.
- A new dynamic tool needs its place in the capabilities panel (`capabilities/build.go`) and the pinned list in `stacks/agents/agents_test.go` if a port is added.
- Merge order: this branch alone. The constitution-digest branch (`docs/constitution-digest-and-spec-terms`, SPEC-015) is not on `main`; plans cite `CONSTITUTION.md:148` until it is.

**First file to open:** `docs/PLANS/cross-cutting/feature-builder-plugins.md` (Decisions table), then this file.
