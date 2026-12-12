---
status: complete
date: 2026-12-11
last_reviewed: 2026-12-12
related_specs: [SPEC-001, SPEC-004, SPEC-005]
related_plans: [core-refinement-roadmap-2026-12-11]
evidence: Measured 2026-12-11 on scratch servers (LFM2.5, Qwen3.6, 16384 window) from their process logs; no code changed for this plan.
---

# More conversation room on a 16k local window: handoff

Step 1 (reserve 4,096) is merged and deployed with PR #440 (2026-12-12, service restart 07:14 GMT); start a new branch from `main` for steps 2-4, which are not built. This is roadmap step 8
plus step 3b, ordered. The owner ruled out `--ctx-size 32768` (the machine will not take it); a larger window should already
work from config alone (the budget follows the serving context, step 5), but that is **untested**.

## Measured (verified, scratch runs 2026-12-11)

- Window 16,384 tokens. Output reserve `max_tokens` = ctx/3 = 5,461 (`budget_policy.go` `LocalBudgetPolicy.Derive`). Prompt room 10,923.
- First request of a chat (system, 37 tools, first message): 7,107 tokens (LFM2.5), 7,341 (Qwen3.6). Conversation room about 3.6k tokens, roughly 10-14k characters.
- The sieve fired at prompt sizes of 10.2-11k tokens: the estimate is accurate, **not early**. The earlier "3.9k characters" is the nominal 4-chars-per-token figure before the learned ratio (`orchestrator/token_ratios.go`, used by `requestLimit`, `request_size.go:55`). Recalibrating the budget gains nothing.
- The core-tools-only trim already exists (`toolpolicy/small_window.go`) but its cutoff is exactly 16,384, so a 16k window keeps every tool.

## Plan, ordered by the evidence (2026-12-12)

1. **Step 1 (done, merged and deployed in #440): reserve 4,096.** Gate passed (see Step 1 status).
2. **[BUILT 2026-12-12, merged in #441; SPEC-005 1.13, audit `2026-12-12-stream-counter-and-short-schemas-ab.md`: L1 stress 3/3, nothing else lower] The stream counter (new, found by the A/B; the biggest lever).** `stream_interceptor.go` counts prose at 0.5 tokens per character; the server's own count is ~4.7 characters per token, so a stream stops at about half its `max_tokens` on every workload (cloud by code reading, **not measured**). Fixing it (prose ratio about 0.22; check that the code ratio and the reasoning count follow) would make a 3,072 reserve cut at ~14k characters and raise every cloud answer cap, but it moves the runaway-stream cut and stuck detection for all workloads, so it is an ask-first change. **Needs from the owner:** a go-ahead. **Gate:** the same rig (`window-eval.py long,reason,chat` + General profile, 3 samples per cell; arms: current counter vs accurate counter at 4,096 and at 3,072), a runaway-stream check (a looping prompt is stopped within the cap) and one cloud stream to measure the cloud ratio. If it passes, re-test a 3,072 reserve (more room still).
3. **[BUILT 2026-12-12, merged in #441; saved only ~600 characters (~150 tokens) on three manifest tools, `propose_source` left alone; first sieve turn 5 to 6] Step 3: shorten the four largest tool schemas** (`propose_source` 2.8k, `newsroom_follow` 2.6k, `schedule_reminder` 2.1k, `memory_update` 1.8k characters; ~2k tokens, static so the cache holds, also cuts cloud cost). **Gate:** General-profile pass count not lower than the baseline recorded here (A 12/14, C 14/14 over 2 samples; use 3+ samples per arm for a decision) and `TestFirstChatRequest_FitsAnEightKWindow`. Needs nothing from the owner but the rig (~40 min per arm).
4. **Step 2 (lowered priority): fixed-size cut of an old tool result.** The recorded chat shows the sieve costs the prompt cache for one or two calls (~3k tokens reprocessed each, ~10-15 s), then it recovers; no recurring divergence in 8 turns. Worth it only if a longer chat shows repeated loss; **gate:** a 16-turn `chat` case with `cached_tokens` per turn. It changes the sieve contract (SPEC agent-loop): ADR and the owner's approval first.
5. **Long-chain reasoning case** for the 1,365-token think budget (the reasoning cases used under 600 completion tokens). Add to `window-eval.py reason` before lowering any reserve further.
6. **Step 4 (deferred):** raise the core-tools-only cutoff to 16k, only if 1-5 leave too little room.

## Original steps (superseded by the plan above; in order; one commit each, TDD, gates after each)

1. **Lower the output reserve on small local windows.** Reserve 4,096 tokens instead of ctx/3 (measured; 3k was too small, see Step 1 status).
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

## Step 1 status (2026-12-12): built and measured; reserve is 4,096, not 3,072

Result of the A/B above (audit: `docs/audits/2026-12-12-small-window-reserve-ab.md`, raw JSON beside it): **3,072 failed rule 1**
(every ~1,200-word answer cut, 0/3), **4,096 passed all three rules** (answers 3/3, reasoning 12/12, General profile 14/14 vs 12/14 on
the old reserve, first sieve one turn later). Built, merged in #440 (git is the owner's): `budget_policy.go` (`smallLocalWindow` 16384,
`smallWindowOutputReserve` 4096), `budget_policy_small_window_test.go` (new), the golden line, the 16k numbers in `llm/*_test.go`,
`assistant/request_size_test.go`, `handlers/admin_view_test.go`; `scripts/window-eval.py` (new eval driver). SPEC-005 1.12 and the ledger are
written. Checks run: `go build ./...`, `go test ./...`, `go run ./tools/check-complexity/`, the harness check. **Not run:** `-race`
(no lifecycle code changed), `npm` tests (no frontend change). **Honest limit:** the gain is small (one turn of eight; 1,365
more prompt tokens), a 1,800+ word answer is now cut where it was not, 3 samples per cell, one model. Reverting is one constant
(`smallLocalWindow = 0`) if the owner prefers the old behaviour. **Next:** step 2 (fixed-size cut of an old tool result) is where
the larger room and cache gain is; measure it with `window-eval.py chat` (first sieve turn, sieve count) the same way.

## Eval and decision rule (written 2026-12-11 BEFORE any result was read)

Method: binaries from the same tree, **A** = `budget_policy.go` from `HEAD` (reserve ctx/3 = 5461), **B** = reserve 3072, later **C** = 4096.
An explicit `max_tokens` cannot make arm A: a local model's override is dropped (`llm/manager.go:934`, `Sync` zeroes it). Each arm is a
scratch backend (own data folder, own ports) on one scratch Qwen3.6 35B A3B at 16384 (the vertex registry's own arguments), run one at a
time; `scripts/window-eval.py` (cases `long`, `reason`, `chat`) and `scripts/prompt-eval.py` (General profile). Arms were confirmed from the
`Sync: model metadata applied` line (A 5461/43692, B 3072/53248, C 4096/49152).

Keep step 1 only if ALL hold, with the same sample count per arm:
1. **No new truncation:** the long-answer and `write_file` cases pass at least as often, with no `budget_exceeded`, char cap or `finish_reason length` that A does not have.
2. **No reasoning loss:** R1-R4 pass at least as often (a drop of more than one sample in twelve is a fail), and the General-profile pass count is not lower.
3. **A real gain:** in the `chat` case the first sieve comes at the same turn or later, recall is not lower, and total sieve firings are not higher.
If 1 or 2 fails, do not ship that reserve; try a smaller cut or take step 3 as the room gain. Thinking tokens draw on the same `max_tokens` on
llama.cpp, so "keep the think budget, cap the answer" is not a middle ground.

## How to rerun the A/B

Build two binaries (copy `backend/` and `stacks/` to a temp dir, swap `budget_policy.go` from `git show HEAD:...`), a data folder per arm
(`settings.yml` with `bind: 127.0.0.1:<port>`, `registry.json` with the one Qwen3.6 entry on its own port; mode 0600/0700), start from outside
`backend/`, `LLM_PROXY_HOME=<dir> proxy auth setup-code` then `POST /admin/api/auth/setup`, `/reauth` and `/tokens` (scope `admin`) for a
token, then `LLM_PROXY_TOKEN=... EVAL_SAMPLES=3 scripts/window-eval.py http://127.0.0.1:<port> <label> <backend log> long,reason,chat`. Stop
only your own PIDs (never `pkill -f`). Qwen3.6 on vertex's iGPU runs ~19 tokens/s: a 3-sample batch is ~40 minutes.

## Measure after each step

Scratch backend method: the roadmap's "How to repeat the measurements" section and `docs/audits/2026-12-12-stream-counter-and-short-schemas-ab.md` (own data folder, a port other than 4001; the 2026-12-11 ledger entries do not hold it). A scratch model does not fit beside production's: Qwen3.6 holds 15.1 of 17.2 GB of VRAM. Record: first-request prompt tokens, cached tokens on the second chat, how many turns fit before the first sieve, and the sieve's `chars`.

## Also owed (from the roadmap)

General-profile eval, `npm run test:visual`, post-deploy journal checks (roadmap Handoff), steps 7, 9, 14.

## First command

`cd backend && go test ./internal/core/orchestrator/ -run Budget` then open `backend/internal/core/orchestrator/budget_policy.go:68`.

## State after 2026-12-12 (steps 2 and 3)

Built and measured, **merged and deployed in #441 (2026-12-12 11:12, v0.208.3)**: stream counter, per-stream counter, char cap 5x, short schemas, tests, SPEC-005 1.13, ledger, audit. Left, in order: (1) done (merged, deployed); the continuation room rule now decides how many continuations a window allows (one on 16k); (2) retest a 3,072 reserve (now only a room-versus-answer-length trade; General needs a long-answer case first); (3) item 5, a long-chain reasoning case; (4) step 2's fixed-size tool-result cut stays low priority (chat first sieve now turn 6, 3 firings).

## State after the 2026-12-12 production check (v0.208.4)

Production's first request is **about 10.3k shared tokens, not the 7.1-7.3k measured on scratch**; room before the first tool call on a 16k window is about 800 tokens, so the scratch results above (sieve at turn 6, ~150 tokens saved) do not carry over. Agent recommendation under the owner's rule "break nothing, slow nothing" (owner to confirm): no core-tools-only for 16k (ruled out 2026-12-12: it drops every MCP, source and panel tool), the 3,072 reserve parked (needs the eval the owner skipped), no persisted token ratio. Local chats are rare (20 of 114 turns in 8 days) but 15 of those 20 used tools, many non-core, which is why a trim is not recommended. Gap attributed (ledger 2026-12-12; LFM2.5 tokenizer): tools 7.7k of the ~10.1k head, system 2.0k; production adds about 2.1k (memory block, MCP and source schemas) plus saved state in three descriptions, so the scratch 7.1k is probably right for a bare install. Left: owner picks (a) shorter static schema wording or (b) state out of the descriptions (reverses ADR-0097 to 0099, helps cache reuse);  a toolset fixed per window is cache-safe, a per-chat one is not. The General-profile eval is skipped by the owner (2 hours of GPU). Numbers: ledger entry 2026-12-12 in `docs/learnings/orchestrator.md`.

## Closed 2026-12-12 (archived)

Decided at the owner's request by the advisor review (the owner delegated the choice and declined the General-profile eval: 2 hours of GPU, "don't ask again"). Every item below that needs a model run is **not built, eval declined**:

- Tool-schema trade for a 16k window, (a) shorter wording of `propose_panel`, `propose_source`, `check_setup` or (b) saved state out of their descriptions (reverses ADR-0097 to 0099 and 0118): **not built.** (a) saved about 150 tokens last time against a 12,288-token room; (b) gains a miss's cost only when a panel, source or setup changes (about 1 s on DeepSeek, about 30 s local) and cross-chat reuse is already 90%+.
- Core-tools-only for 16k (step 4): **ruled out**; 15 of 20 local turns used tools, many outside the core.
- 3,072 reserve, the long-chain reasoning case, the 16-turn sieve case, fixed-size cut of an old tool result: **not built, eval declined** (each needs a model run).
- Persisted token ratio: not built (one sieved chat per model per restart).
- Evidence and numbers: `docs/learnings/orchestrator.md` (2026-12-12 entries), `docs/audits/2026-12-12-cloud-baseline-deepseek.md`.
