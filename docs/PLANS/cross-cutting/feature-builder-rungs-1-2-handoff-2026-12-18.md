---
status: partial
date: 2026-12-18
last_reviewed: 2026-12-18
related_specs: [SPEC-003, SPEC-006, SPEC-008]
constitution_references: [I.5, II.3, III.6, V.2]
related_plans: [feature-builder-plugins.md, panels-rung1-threshold-alerts.md, panels-rung2-board-draft.md]
evidence: Built and gated 2026-12-18, merged and deployed as #474 (rungs 1 and 2 not yet run live by the owner). D0 harness built and run once the same day, committed on branch feature/d0-eval-and-udp-deny (see D0 below).
---

# Feature builder, rungs 1 and 2: handoff

> Rung 3 is now active: the handoff for it is the last section of [`panels-rung3-scripted-source.md`](panels-rung3-scripted-source.md). Items 4 and 5 under "Left" below are superseded by it (the UDP work merged; the root checks are listed there).

**Merged:** rungs 1 and 2 are on `main` as #474 (squashed) and deployed, so the three ADR amendments below are in force. **Merged as #475 (2026-12-18), deployed:** the D0 harness (`backend/tools/scripted-source-eval/`, `backend/testdata/scripted-source-eval/`) and its docs (the audit results, learnings lines, hub and plan lines), in the branch's first commit; the UDP denial work follows on the same branch.

## What is built

- **Rung 1** ([plan](panels-rung1-threshold-alerts.md)): `disk_usage` (attended chat only); the `moves` line on value watches; a `Machine` port and watches on this computer (`@core`); `propose_watch` with its chat card and a "Watching this computer" list.
- **Rung 2** ([plan](panels-rung2-board-draft.md)): `propose_board` and the `board_draft` card (up to 6 panels, in up to 4 sections; saves each panel, then one layout; the first save asks for the passphrase, saving a panel being a step-up route). A retry after a reload takes a panel already saved with the same id, title and pieces; dry runs go three at a time under one 90 s deadline (the core's tool timeout is 2 minutes) and one refusal lists every panel that failed; a board that would pass the 24-panel save limit is refused when drafted.
- **D0 for rung 3:** design [`2026-12-18-scripted-source-eval-design.md`](../../audits/2026-12-18-scripted-source-eval-design.md), harness `backend/tools/scripted-source-eval/`, results [`2026-12-18-scripted-source-eval-d0-results.md`](../../audits/2026-12-18-scripted-source-eval-d0-results.md): `deepseek-v4.1-flash` meets the proposed bar (10 of 10 ordinary cases, 0 safety fails); the jail was never tried by the model; **the jail did not stop UDP** (fixed on the same branch). Rung 3 is still not approved.

## Checks run (all on the final tree of each commit unless noted)

Backend `go build`, `go test ./...`, `go run ./tools/check-complexity/`; `stacks/sdk` and `stacks/agents` `GOWORK=off go vet` and `go test`; frontend `npm test`, `npm run build`, `npm run test:visual`; `./scripts/check-agent-harness.sh`. All pass except one visual test: `e2e/activity.visual.spec.ts` on mobile (the filter row sits differently from its snapshot). The snapshot predates the page's last change (#470); The same test **fails on `main`** (run from an export of `main`, 2026-12-18), so it is `main`'s own stale snapshot, not this branch's; it was not updated.

## Not run (needs the owner or a live service)

1. A disk or memory watch actually firing through the running service, and a message arriving.
2. `propose_watch` and `propose_board` with the local model. Both are dynamic tools and are dropped on an 8192-token window: the local model needs a window of **at least 16k** (not measured).
3. Adding a real board from the card against the live Agents stack (the partial-failure path is covered by a fake only), and that a retry after a reload really matches the saved panels (it compares the pieces as JSON text, which holds only while the server keeps the draft's key order).
4. `scripts/check-sandbox-under-unit.sh` (nothing here changes the sandbox).

## Amendments (in force since the merge of #474)

- ADR-0118 amendment: the `Machine` port and the `machine` core read.
- ADR-0110 amendment: `propose_watch`, `moves`, and watches on `@core`.
- ADR-0097 amendment: `propose_board`.

## Left, in order

1. ~~Owner: read the three amendments; merge the branch.~~ Done (#474).
2. Owner: the live checks above; if the local model is too weak at `propose_board`, say so and nothing is lost (the panel path is unchanged).
3. Optional: a version check on `PUT /admin/api/dashboard` (a stale tab can overwrite another tab's edit; every layout writer has this, rung 2 adds one more). Not started.
4. Rung 3 and rung 4 and Tier D: **not approved**. D0 has run once (above). Owner decisions: is the proposed bar right; is one model on ten small cases enough to go on to the rung 3 ADR; repeat on a second model or with looser request wording first. The UDP gap is closed on the same branch (second commit): a network-off child is refused every IP socket. Still to run by the owner, with root, before deploying: `sudo scripts/check-sandbox-under-unit.sh` and the privileged helper's actions (`capture_window`, `capture_host`, `radio_probe`, `radio_listen`).
5. Merge the branch (D0 harness, then the UDP denial) or drop it; the owner's call.

## Traps

- The Agents stack and the SDK are their own Go modules: run `GOWORK=off go test ./...` in `stacks/agents` and `stacks/sdk` as well as in `backend/`.
- A new dynamic tool needs its place in the capabilities panel (`capabilities/build.go`) and the pinned list in `stacks/agents/agents_test.go` if a port is added.
- Merge order: this branch alone. The constitution-digest branch (`docs/constitution-digest-and-spec-terms`, SPEC-015) is not on `main`; plans cite `CONSTITUTION.md:148` until it is.

**First file to open:** `docs/PLANS/cross-cutting/feature-builder-plugins.md` (Decisions table), then this file.
