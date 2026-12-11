---
status: partial
date: 2026-12-11
last_reviewed: 2026-12-11
related_specs: [SPEC-001, SPEC-004, SPEC-005]
related_plans: [core-refinement-roadmap-2026-12-11]
evidence: Measured 2026-12-11 on scratch servers (LFM2.5, Qwen3.6, 16384 window) from their process logs; no code changed for this plan.
---

# More conversation room on a 16k local window: handoff

Branch `core-hardening` (PR #440, pushed; do this work on the same branch). Nothing below is built. This is roadmap step 8
plus step 3b, ordered. The owner ruled out `--ctx-size 32768` (the machine will not take it); a larger window should already
work from config alone (the budget follows the serving context, step 5), but that is **untested**.

## Measured (verified, scratch runs 2026-12-11)

- Window 16,384 tokens. Output reserve `max_tokens` = ctx/3 = 5,461 (`budget_policy.go` `LocalBudgetPolicy.Derive`). Prompt room 10,923.
- First request of a chat (system, 37 tools, first message): 7,107 tokens (LFM2.5), 7,341 (Qwen3.6). Conversation room about 3.6k tokens, roughly 10-14k characters.
- The sieve fired at prompt sizes of 10.2-11k tokens: the estimate is accurate, **not early**. The earlier "3.9k characters" is the nominal 4-chars-per-token figure before the learned ratio (`orchestrator/token_ratios.go`, used by `requestLimit`, `request_size.go:55`). Recalibrating the budget gains nothing.
- The core-tools-only trim already exists (`toolpolicy/small_window.go`) but its cutoff is exactly 16,384, so a 16k window keeps every tool.

## Steps (in order; one commit each, TDD, gates after each)

1. **Lower the output reserve on small local windows.** Reserve about 3k tokens instead of ctx/3 (about 2.4k more prompt tokens, about 9k characters, about 65% more conversation).
   - Where: `LocalBudgetPolicy.Derive` (`backend/internal/core/orchestrator/budget_policy.go:68`), only when `cfg.MaxTokens == 0` and the window is small (decide the cutoff; keep the large-window formula unchanged).
   - Trap: `max_tokens` also sizes stuck detection and the stream content cap (comment at `budget_policy.go:~103`); check every reader of `MaxTokens` before changing it. `manager.go:730` and `serving_fingerprint.go:146` reset it on a changed serving context, so the sync must derive the same value.
   - Test first: a table test on `Derive` (16384 gives the new reserve, 32768 and 8192 unchanged); then a scratch run of a long answer (ask for 3,000 tokens of output) to see what a cut-off looks like. Not yet measured.
   - Docs: SPEC-005 changelog line, ledger entry in `docs/learnings/orchestrator.md`.
2. **Step 3b: cut an old tool result to one fixed size the first time it is cut.** Today `sieve.go:267` and `request_size.go` `cutText` size the cut from the room left, so one old result is cut differently each turn and the cache diverges there.
   - First confirm (inference, not traced) which of the two made the cut on a recorded run; then test: the same history prepared on two turns yields byte-identical older messages.
   - Docs: ADR if it changes the sieve contract (agent-loop SPEC), pitfall if a trap is found.
3. **Shorten the four largest tool schemas** (`propose_source` 2.8k, `newsroom_follow` 2.6k, `schedule_reminder` 2.1k, `memory_update` 1.8k characters; about 2k tokens). Static, so the cache holds; also cuts cloud cost.
   - Risk: small models call tools less accurately. Run the General-profile eval (`scripts/prompt-eval.py`, needs a scratch backend and a model) before and after; keep the change only if it is unchanged. Ship this step only with that result.
   - Tests that pin tool descriptions may need updating; `TestFirstChatRequest_FitsAnEightKWindow` (`request_size_test.go`) is the size guard.
4. **Deferred: raise the core-tools-only cutoff to 16k.** Drops weather, agenda and newsroom tools on 16k chats. Only if 1-3 leave too little room. The tool set must stay fixed per window (never per turn) or the cache is lost.

## Measure after each step

Scratch backend method is in `docs/learnings/orchestrator.md` (2026-12-11 entries: own data folder, bind 4011, setup code and reauth for a POST-capable token, vertex's arguments). Record: first-request prompt tokens, cached tokens on the second chat, how many turns fit before the first sieve, and the sieve's `chars`.

## Also owed (from the roadmap)

General-profile eval, `npm run test:visual`, post-deploy journal checks (roadmap Handoff), steps 7, 9, 14.

## First command

`cd backend && go test ./internal/core/orchestrator/ -run Budget` then open `backend/internal/core/orchestrator/budget_policy.go:68`.
