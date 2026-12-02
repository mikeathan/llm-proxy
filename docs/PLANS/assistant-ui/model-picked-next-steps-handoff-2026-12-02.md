---
status: partial
date: 2026-12-02
last_reviewed: 2026-12-02
related_specs: [SPEC-003, SPEC-001]
constitution_references: [V.2, V.3]
related_plans: [model-picked-next-steps.md, ../cross-cutting/chat-scan-followups-handoff-2026-12-01.md]
evidence: v0.152.0 (#352), v0.153.0 and v0.154.0 merged and checked live on vertex 2026-12-02; v0.155.0 uncommitted on branch next-steps-pick-log; checks listed below.
---

# Next steps the model picks: handoff

**Status:** partial. v0.152.0 is merged and deployed; its live check found three gaps, fixed on the branch below. Design and spike:
[the plan](model-picked-next-steps.md), ADR-0095 (amended), SPEC-003 2.96 and 2.97.

## Branch and commit state

- Branch `next-steps-topics-and-pending` from `main` at #352 (v0.153.0), one commit, pushed; v0.153.0 merged and deployed.
- v0.154.0 (log of each pick and why picks were dropped, SPEC-003 2.98): PR #354, merged and deployed.
- v0.155.0 (SPEC-003 2.99: steps scroll into view, `kept` action ids in the log, fixed steps after file, radio, reminders, newsroom and
  network-info chats): **uncommitted** on `next-steps-pick-log` (the owner asked not to commit yet). It needs its own branch from `main`
  before a PR, since #354 is merged.

## Checks

Run: `go vet ./...`, `go test -count=1 ./...` (pass), `go test -race` on `core/chat`, `core/assistant`, `core/nextsteps`, `core/netaudit/...`,
`core/proxy` (pass), `go run ./tools/check-complexity/` (no new violation), `npm test` (425 files pass), `npm run build`,
`npx playwright test e2e/assistant-next-steps.visual.spec.ts` (4 pass), `./scripts/check-agent-harness.sh`.

**Not run:** the full `npm run test:visual` (about 20 specs already failed on a clean tree, see earlier handoffs); the live service on
vertex for v0.153.0; a cloud model.

## Left, in order

1. **Owner:** commit v0.155.0 (new branch from `main`), merge, deploy. On vertex: "What did the last network audit find?" on the phone:
   every chip in view without scrolling, and the log line `kept [...]` names each one; "List the files in my workspace" (fixed chips
   only, no file name); "Look for secrets in agent files" (offers "Check this computer for changes"); "Remind me in 10 minutes to stretch"
   (offers "Show my reminders"); a radio digest question with the Radio stack on.
2. If a capability chat still shows one chip, read `picks` in the log first: one pick means the prompt's "at most 3" let the model stop;
   only then consider asking for two when two or more actions fit.
3. More actions when wanted: a row in `core/nextsteps/actions.go` with its topics, a `toolTopics` row in `nextsteps.go` for a new tool.

## Traps

- A list tool must fit its output to `proxy.ResultCap(ctx)` (`proxy.FitCount`) and draw facts from what it listed (pitfall 82);
  `Agent.noteFacts` drops the facts of a result still over the cap and logs "next steps: facts dropped".
- The chat package's test guardrails hide `network_scan` and `audit_start`: a full `Execute` test needs `host_check` (learnings).
- While the pick runs the turn is answered: `Running`/`Queued` say false. Harmless: the pick writes nothing.

## First step

`gh pr view` for the branch, then the vertex checks above.
