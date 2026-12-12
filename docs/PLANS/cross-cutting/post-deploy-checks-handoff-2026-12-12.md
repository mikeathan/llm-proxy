---
status: partial
date: 2026-12-12
last_reviewed: 2026-12-12
related_specs: [SPEC-001, SPEC-005, SPEC-013]
related_plans: [core-refinement-roadmap-2026-12-11]
evidence: Production journal and admin API read on vertex 2026-12-12 after v0.208.4 (commit d52104f9, #442) deployed; numbers in docs/learnings/orchestrator.md and docs/audits/2026-12-12-cloud-baseline-deepseek.md.
---

# Post-deploy checks, attention, core-loop and mobile passes: handoff

**Status: partial.** Replaces the earlier version of this file (the post-deploy journal checks it reported are closed: audit
`docs/audits/2026-12-12-cloud-baseline-deepseek.md`, ledger `docs/learnings/orchestrator.md`).

## Branch and commit state

Branch `attention-mute-and-mobile-labels-2026-12-12`, cut from `main` at 79d88332 (#445). **Not pushed, no PR; the push and the PR wait on the owner's word.**
Commits, oldest first: (1) `/mute` and `/unmute` plus the first mobile label pass; (2) a mute is visible in Settings and quiets the digest;
(3) split of `session.go`, `tool_exec.go`, `stream.go` (code moved unchanged); (4) automation runs keep the provider-reported tokens (cost ledger Phase 1);
(5) slash-helper alignment, `/mute` preview; (6) the attention glance on `/reminders`, digest and `/unmute` wording, docs; (7) model call counts keep cached tokens and the autonomous slice (ledger Phase 2, ADR-0138);
(8) two complexity refactors proved by a differential test and a race test (baseline now 39); (9) run details and history show reported tokens (+ the fix that keeps a failed run's error ahead of its tokens on a phone row). Each commit carries the rebuilt
`frontend_dist/index.html` when the frontend changed, as earlier PRs did. Merge order: none depends on another open branch.

## Built and checked (2026-12-12)

`go build`, `go test ./...`, `go run ./tools/check-complexity/` (no new violation), `npm test`, `npm run build`, `npm run test:visual`, `./scripts/check-agent-harness.sh`.
`-race` was run on `modelstats`, `usagecount` and `eventbus` only. Bundle measured (entry chunk 592 kB, 198 kB gzip) and left as is. Not run live on vertex: `/mute` and everything above (needs a deploy).
SPEC-009 1.22 to 1.24, SPEC-007 1.29; ADR-0137 unchanged.

## Left, in order

1. **Re-read `GET /admin/api/attention/held` on vertex** after the 08:00 digest (a scheduled reminder fires 2026-12-13 09:00 UTC). It means something only if a quiet-hours notice was held; do not force one.
2. **Cost ledger Phase 3 or 4** (inbound `/v1` capture; prices and the Usage view). Phase 2 was built as an extension of `modelstats` (ADR-0138, no SQLite). The spend cap waits on Phase 4 (prices).
3. **Owner decisions:** the attention glance option B (needs a `quiet_until` server field), presence routing ("the channel you used last"), the Autonomy UX screens for goals, channels and consolidation (backends do not exist).
4. **Eval-gated, not built, do not ask for a GPU window again:** roadmap step 8 remainder (toolsets, 3,072 reserve, fixed-size cut of an old tool result, 16-turn sieve case), step 3b/3A, the prompt trims eval.
5. **More complexity debt, next branch, each with a differential test:** `computeNextResponse`, `GetInstance`, `generatePlanContent`, `enrichMetadataFromProviders`.
6. **Newsroom watch timeouts:** wait for a logged failure with `content_chars` and `reasoning_chars`.

## Traps found

- A scripted file split must compute line numbers after any earlier edit of the same file, or anchor on function names; the complexity baseline is keyed by file path.
- A command's `Examples` are drawn as buttons: never an empty one; they are not shown while a Preview text is.
- `beforeEach(() => mock.mockReset())` returns the mock, which vitest calls as cleanup (use braces).
- A state a command sets needs a reader on every surface and every timer that can act on it (the mute first missed the web page and the digest).

First file to open: `docs/PLANS/autonomy/attention-policy.md` -> Remaining Work.
