---
status: partial
date: 2026-12-02
last_reviewed: 2026-12-02
related_specs: [SPEC-003, SPEC-007, SPEC-006, SPEC-009, SPEC-001]
constitution_references: [II.3, III.3, V.2]
related_plans: [feature-builder-tier-a-design.md, feature-builder-examples.md, feature-builder-plugins.md]
evidence: v0.156.0 built 2026-12-02 (SPEC-003 2.100); checks listed below. Replaces the Tier A handoff of 2026-11-30, the chat scan follow-ups handoff of 2026-12-01 and the next-steps handoff of 2026-12-02 (that work is merged and the owner checked it live).
---

# Feature Builder, Tier A: handoff (what is left after v0.156.0)

**Status:** partial. Everything Tier A asked the code to do is built and, apart from v0.156.0, merged (A1 to A7, the draft card,
model-picked next steps). What is left is the owner's: review and merge v0.156.0, the live checks below, and the G3 script list. Design:
[feature-builder-tier-a-design.md](feature-builder-tier-a-design.md).

## Branch and commit state

- v0.156.0 is **uncommitted** in the working tree of `next-steps-scroll-and-more-steps` (already merged as #355, so the tree is `main`
  plus this change). Creating a branch was refused to the agent; the owner runs `git switch -c feature-builder-tier-a-finish origin/main` (the
  uncommitted changes move with it; basing on `origin/main` leaves out the pre-squash commits of #355), stages with `git add -A` (five
  files are new, among them `useDraftHandoff.ts`, which the card and the form import), reviews, commits with the built `frontend_dist/index.html`, and opens the PR.
- A stash named `stale-newsroom-x-search-source-2026-11-30` may still hold old copies of work already on `main`; drop it when you agree.

## Built in v0.156.0 (SPEC-003 2.100)

Items 4 to 6 of SPEC-003 2.100 (the tool-limit step-up, offers kept across a reload, device-name labels) are the owner's three
decisions of 2026-12-02. They are listed in the SPEC entry, not repeated here.

1. **"Change it" on the draft card**: the new-automation form opens with the draft filled in (`useDraftHandoff`, a one-shot key in the
   route, never the task text); Create keeps the draft's tools as `allowed_tools`.
2. **An automation's tool limit and recording survive an edit**: the list returns `allowed_tools`; the form carries it and
   `recording_ref` through an update (pitfall 83). Before this, an automation saved from a draft was allowed every tool after one edit.
3. **The `capabilities` tool answers for this chat** (the A2 gap): the agent hands it the tools its model is shown
   (`models.WithShownTools`, `Agent.withShownTools`); a hidden tool says where the guardrail switch is (`LocalToolRegistry.HiddenFix`,
   wired with `guardrailFixOf`), and MCP, stack and `delegate` tools are listed.

**Checks run:** `go vet ./...`, `go test -count=1 ./...` (pass), `go run ./tools/check-complexity/` (no new violation), `npm test`
(426 files, 3891 tests pass; one earlier run beside `go test` had 2 failures that did not repeat in two runs), `npm run build`,
`npx playwright test e2e/assistant-draft-card.visual.spec.ts e2e/automations.visual.spec.ts` (pass, desktop and phone),
`./scripts/check-agent-harness.sh`. **Not run:** the full `npm run test:visual` (about 20 specs already fail on a clean tree, see
earlier handoffs), `-race` (no concurrency changed), the live service on vertex, a cloud model.

## Left, in order (each needs the owner)

1. **Merge v0.156.0**, deploy, then on vertex: a draft in chat ("Scan my network every night at 2"), press **Change it**, change the
   hour, Create; the automation's page shows the draft's tools ("May use" in Edit's review). Edit it once more and check the tools are
   still there. Ask "What can you do?" in a workspace whose guardrails turn the terminal off: `execute_terminal_command` reads "not
   available" with the Agent Guardrails switch.
2. **Live checks still owed from earlier PRs:** #349: Stop while a model loads, the stopped chat in the list, the Telnet false alarm
   (a services scan on .125). #348: `audit_start` in a chat; the grouped Automations page in a browser. A7: the folder setup card in
   the browser (its preview route was checked).
3. **Decisions taken 2026-12-02 ("yes to all") and built in v0.156.0:** device names in chat as screen labels only (ADR-0096);
   chips and cards kept across a reload (this browser); "Let it use every tool" in the automation form, the server asking for the
   passphrase. On vertex: name a device, ask about its address, see "(name)" beside it; reload a chat with chips and a draft card;
   lift a draft automation's limit and save (the passphrase dialog opens).
4. **G3, reviewed nmap scripts beyond the current 15** (13 in `checkTable`, `sslv2` and `ssl-heartbleed`, plus the two deep-check
   scripts): none is proposed; name one when you want it and it gets the same review.
5. When 1 to 4 are done, archive the Tier A design and the worked examples (harvest first) and delete this handoff. The plugins plan
   (Tier D) stays: it is gated on asking you again.

## Traps

- An automation update replaces the whole automation (pitfall 83): a new field goes in the list, the form's data and its payload.
- A new start field for the automation form goes in `AutomationStart`, `AutomationsView`'s `start` and the form; the component test
  passes `start` straight in and cannot catch a view that drops it (learnings, admin-ui).
- A list tool fits its output to `proxy.ResultCap(ctx)` and draws facts only from what it listed (pitfall 82).
- `host_check` is hidden in a connector chat as well as in an unattended run; a quick check and an audit `Look` share `take`, so
  anything added there must say what a quick check does with it (write nothing, learn nothing).
- The model never supplies an nmap flag (`nmap/argv.go` header); a profile is a mode-table row.
- `stacks/newsroom` is not in `go.work`: `cd stacks/newsroom && GOWORK=off go test ./...`. A fresh worktree needs `npm ci` in
  `frontend/`.

## First step

`git status` and `git diff HEAD --stat` to see v0.156.0, then item 1.
