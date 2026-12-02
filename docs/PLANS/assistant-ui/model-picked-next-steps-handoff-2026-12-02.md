---
status: partial
date: 2026-12-02
last_reviewed: 2026-12-02
related_specs: [SPEC-003, SPEC-001]
constitution_references: [V.2, V.3]
related_plans: [model-picked-next-steps.md, ../cross-cutting/chat-scan-followups-handoff-2026-12-01.md]
evidence: Branch assistant-model-picked-next-steps (v0.152.0); checks listed below.
---

# Next steps the model picks: handoff

**Status:** partial. Built and checked locally; the live check is the owner's. Design and spike: [the plan](model-picked-next-steps.md),
ADR-0095, SPEC-003 2.96.

## Branch and commit state

- Branch `assistant-model-picked-next-steps` from `main` at #350, one commit, pushed, PR open (see the PR list). It tracks
  `origin/main`: push with `git push -u origin assistant-model-picked-next-steps`, never a bare `git push`.
- Independent of PR #351 (the memory plan, docs only); either can merge first.

## Checks

Run: `go build ./...`, `go vet ./...`, `go test -count=1 ./...` (pass), `go test -race` on `core/chat`, `core/assistant`,
`core/nextsteps`, `core/netaudit/...` (pass), `go run ./tools/check-complexity/` (no new violation), `npm test` (424 files pass when run
alone; 3 timed out while the Go suite ran beside it), `npm run build`, `npx playwright test e2e/assistant-next-steps.visual.spec.ts`
(2 pass), `./scripts/check-agent-harness.sh` (pass). Spike against vertex's Qwen3.5 35B A3B before building (10 cases, in the plan).

**Not run:** the full `npm run test:visual` (about 20 specs already failed on a clean tree, see earlier handoffs); the live service on
vertex; a cloud model (thinking stays on for cloud models; the call allows 2048 tokens for that).

## Left, in order

1. **Owner:** merge, deploy, then on vertex: a discover scan, then "Look closer"; a computer check; "what did the audit find?". Chips
   should arrive a few seconds after each answer, and none after a plain question. Then try one on a cloud model.
2. If picks are poor on a model, the prompt is `prompts.NextStepsPrompt` and the action words are in `core/nextsteps/actions.go`.
3. More actions when wanted (granted folders, reminders, Newsroom): one row each, and facts from the tool.

## Traps

- The chat package's test guardrails hide `network_scan` and `audit_start`: a full `Execute` test needs `host_check` (learnings).
- While the pick runs the turn is answered: `Running`/`Queued` say false, so the active-work check allows a runtime-data clear in
  those seconds. Harmless: the pick writes nothing.
- A pick that finishes in the instant between the owner pressing Send and the server cancelling it can publish stale chips; they are
  hidden while the new run loads and a new offer goes first. Not seen; noted only.

## First step

`gh pr view` for the branch, then the vertex checks above.
