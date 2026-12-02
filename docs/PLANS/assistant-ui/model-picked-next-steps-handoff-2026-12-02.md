---
status: partial
date: 2026-12-02
last_reviewed: 2026-12-02
related_specs: [SPEC-003, SPEC-001]
constitution_references: [V.2, V.3]
related_plans: [model-picked-next-steps.md, ../cross-cutting/chat-scan-followups-handoff-2026-12-01.md]
evidence: v0.152.0 (#352) and v0.153.0 merged and checked live on vertex 2026-12-02; v0.154.0 (pick log) uncommitted on next-steps-topics-and-pending; checks listed below.
---

# Next steps the model picks: handoff

**Status:** partial. v0.152.0 is merged and deployed; its live check found three gaps, fixed on the branch below. Design and spike:
[the plan](model-picked-next-steps.md), ADR-0095 (amended), SPEC-003 2.96 and 2.97.

## Branch and commit state

- Branch `next-steps-topics-and-pending` from `main` at #352 (v0.153.0), one commit, pushed; v0.153.0 merged and deployed.
- v0.154.0 (log of each pick and why picks were dropped, SPEC-003 2.98) is **uncommitted** in the working tree of that same branch.
  The owner moves it to a new branch and commits it.

## Checks

Run: `go vet ./...`, `go test -count=1 ./...` (pass), `go test -race` on `core/chat`, `core/assistant`, `core/nextsteps`, `core/netaudit/...`,
`core/proxy` (pass), `go run ./tools/check-complexity/` (no new violation), `npm test` (425 files pass), `npm run build`,
`npx playwright test e2e/assistant-next-steps.visual.spec.ts` (4 pass), `./scripts/check-agent-harness.sh`.

**Not run:** the full `npm run test:visual` (about 20 specs already failed on a clean tree, see earlier handoffs); the live service on
vertex for v0.153.0; a cloud model.

## Left, in order

0. **v0.154.0:** commit on a new branch, merge, deploy. On the next live check read the service log for "next steps picked": `picks` and
   `dropped` say whether one chip means the model picked one or its other picks failed the checks. Only then decide whether the
   prompt should ask for two or three steps when two or more actions fit (conv_20261202080319 got one chip after a computer check).
1. **Owner:** merge, deploy, then on vertex: "What did the last network audit find?", then an "Explain" chip from it (the model should
   explain without saying it lacks details); "Check this computer for changes"; "Look for secrets in agent files" (no chips, no waiting
   line); after each capability answer "Finding next steps…" shows until the chips arrive.
2. **Owner decision:** steps after file chats (`list_directory`, granted folders). File names can be agent-written, so a chip should not
   carry one; fixed steps only (for example "Look for secrets in agent files")?
3. More actions when wanted: a row in `core/nextsteps/actions.go` with its topics, a `toolTopics` row in `nextsteps.go` for a new tool.

## Traps

- A list tool must fit its output to `proxy.ResultCap(ctx)` (`proxy.FitCount`) and draw facts from what it listed (pitfall 82);
  `Agent.noteFacts` drops the facts of a result still over the cap and logs "next steps: facts dropped".
- The chat package's test guardrails hide `network_scan` and `audit_start`: a full `Execute` test needs `host_check` (learnings).
- While the pick runs the turn is answered: `Running`/`Queued` say false. Harmless: the pick writes nothing.

## First step

`gh pr view` for the branch, then the vertex checks above.
