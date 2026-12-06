---
status: partial
date: 2026-12-06
last_reviewed: 2026-12-06
related_specs: [SPEC-004, SPEC-001, SPEC-007]
constitution_references: [II.12]
related_plans: [memory-recall-and-dream-plan.md, memory-consolidation.md]
evidence: docs/audits/2026-12-06-memory-recall-measure.md, scripts/memory-search-eval.py
---

# Memory recall and dream: what is left (handoff, 2026-12-06)

Replaces nothing; delete this file when the decisions below are made and built (harvest into the plan first).

## State

- **Branch:** `memory-recall-measure`, off `main` at `ef449ef6` (v0.176.0 merged). **Nothing is committed or pushed; version not bumped.** Check with `git status`.
- **Built (uncommitted):**
  - `session_search` matches any word (3+ letters), ranks by distinct words matched, newest first among equals, reads all 100 conversations then cuts to the limit
    (`backend/internal/core/tools/session_search.go`, tests in `session_search_test.go`, manifest text in `manifests/memory.json`; SPEC-004 3.6).
  - `scripts/memory-search-eval.py` (Phase 0 eval; header says how to run it against a scratch backend only: it deletes memories) and a one-number change in `scripts/evallib.py` (tool result kept to 600 chars).
  - Docs: audit `docs/audits/2026-12-06-memory-recall-measure.md`, plan status, SPEC-004 3.6, learnings line, README rows.
- **Checks run:** `go build ./...`; `go test ./internal/core/tools/ ./internal/core/toolregistry/` pass; complexity check OK (no new violations); harness check PASS.
  **Not run:** the full `go test ./...`, frontend, `-race` (no concurrency changed).
- **Not measured after the change:** only Qwen4 S1 and S2 were re-run on the Phase 2 build (both found via `session_search`); Qwen3.6, S4 and S5 were not.
- **Untracked result files** `scripts/p0b-*.json`, `p0c-*.json`, `p0e-*.json`: leave them out of the commit (the audit has the tables).

## Findings that need your decision

1. **Phase 3, meaning-based search.** Trigger met: 3 of 7 paraphrases missed on both Qwens. The cause is `memory_search` returning unrelated facts that share word stems
   (the right fact was never in the result), which also suppresses the "latest facts" fallback. Needs an ADR and your approval (AGENTS.md: heavy dependency). A cheaper first
   option for the ADR to weigh: rank results and show the fallback list unless most of the query's words matched.
2. **Qwen4 reasoning.** Vertex starts it with `--chat-template-kwargs {"reasoning_effort":"low"}`, but the app sends `reasoning_effort=medium` and the server answers 400
   (accepts low, high, xhigh). Check the production model entry; in the scratch runs it only worked with `reasoning_enabled:false`.
3. **Nemotron entry.** One run works but is slow (30–175 s a question) and three answers were the question repeated back (N1, N4, P3). Looks like a template/reasoning setting.
4. **Search counters.** In-memory counters of misses were skipped; where would they show (an admin endpoint, the Memory page)? Your call.
5. **Fallback list omits user-scope facts** once there are 8 or more workspace facts (`missMessage` in `memory_tools.go`). Small generic fix, no decision needed unless you want it in this PR.

## Left, in order

1. Commit the branch (needs your yes): code + tests + docs; `git diff HEAD` review first. Suggest the PR text via `pr-commit-message`.
2. Decide items 1–5 above.
3. Phase 3 ADR (if yes), then build and re-measure with `scripts/memory-search-eval.py` against a scratch backend (about 10 min per Qwen, 20 for Nemotron).
4. Phase 4 reviewed consolidation (`memory-consolidation.md`); cheap first slice: stale/unused sweep with no model.

## Traps

- The eval deletes every memory in its workspace and the user scope. **Scratch backend only**, started with cwd outside `backend/` and `--data <scratch>`; sign-in is compulsory
  (setup code, passphrase, then `POST /admin/api/auth/reauth` and `/auth/tokens` for an admin token). Models were added as `openai` type with a key whose `base_url` is
  `http://vertex.local:4001/v1` (key value unused). Warm each model before a run: the first call returns `{"status":"starting"}`.
- Conversations are not cleared with memories: use a workspace per run (the script does).
- `session_search` includes the current chat's own question, which matches every word and takes a slot. No conversation id reaches the tool's context today.
- A "found" verdict is a word check; a negative answer that repeats the word counts as found. Read the answers in the JSON.
- The scratch server was stopped (it was started from `scratchpad/lp-bin`; check `lsof -tiTCP:4001` and the command line before killing anything).

## First file to open

`docs/audits/2026-12-06-memory-recall-measure.md`, then `docs/PLANS/memory/memory-recall-and-dream-plan.md` (Remaining Work).
