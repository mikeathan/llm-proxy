---
subsystem: agent-loop
tags: [budget, small-window, eval]
result: worked
status: reference
last_reviewed: 2026-12-12
date: 2026-12-12
---

# Small-window output reserve: A/B on Qwen3.6 at 16,384 (2026-12-12)

Question: does lowering the local output reserve from ctx/3 (5,461 tokens) buy conversation room without hurting answers?
Raw results: [`2026-12-12-small-window-reserve-ab/`](2026-12-12-small-window-reserve-ab/) (JSON per arm). Driver: `scripts/window-eval.py` (cases `long`, `reason`, `chat`) and `scripts/prompt-eval.py` (General profile).

**Method.** One model, Qwen3.6 35B A3B, the registry's own arguments, `--ctx-size 16384`, on scratch backends (own data folders, ports 4011-4013), one arm at a time, 3 samples per case. Three binaries from one tree differing only in `budget_policy.go`: **A** = `HEAD` (reserve ctx/3 = `max_tokens` 5461, `context_budget` 43,692), **B** = 3,072 (53,248), **C** = 4,096 (49,152). Arms were confirmed from the `Sync: model metadata applied` line. An explicit `max_tokens` cannot build arm A: a local model's override is dropped (`llm/manager.go:934`). The decision rule was written before any result was read (small-window handoff).

| Case (3 samples each) | A 5461 | B 3072 | C 4096 |
|---|---|---|---|
| L3: "about 1,200 words" completes (the model writes 7.9k-9.3k characters, ~1,330-1,450 words) | 3/3 (server: 2,022-2,164 tokens) | **0/3** (cut at 6.9-7.0k characters) | 3/3 (7.9k-8.6k characters, cut would be ~9.25k) |
| L1: 2,500-word answer (stress) | cut 3/3 | cut 3/3 | cut 3/3 |
| L2: 150-line `write_file`, compiles | 3/3 | 3/3 | 3/3 |
| R1-R4 reasoning (12 runs) | 12/12 | 12/12 | 12/12 |
| Chat, 8 turns of ~4.5k-character reads: first sieve at turn | 4 (3/3) | 6 (2/3), none (1/3) | 5 (3/3) |
| Chat: sieve firings in 8 turns | 6 | 4 | 5 |
| Chat: recall of 8 code words | 3/8 | 3/8, 3/8, 8/8 | 3/8 |
| General profile (7 cases x 2) | 12/14 (P4 called the reminder twice, 2/2) | not run | 14/14 |

**Findings.**
1. **The token budget ends the stream, not the server.** `interceptChunk` counts about 2.2 characters per token, so a 3,072 cap stops a stream at ~6.9k characters (~690 words), a 5,461 cap at ~12.3k. Log marker: `token budget exceeded, terminating stream` / `stream ended | end_reason budget_exceeded` (there is no `finish_reason` then). B therefore cut every ordinary long answer (all three L3 streams ended at 6,896-6,974 content characters); the code and reasoning cases were unaffected. The server's own count for the same text is ~4.5-4.9 characters per token (C: 8,556 characters, 1,740 completion tokens), so the interceptor over-counts about 2x: **every local stream, and (code read, not measured) every cloud stream, stops at about half its real `max_tokens`.** The counter (`stream_interceptor.go`, `proseTokenRatio` 0.5, not gated by workload) is the real defect; the reserve was tuned around it.
2. **Reasoning did not suffer** at a think budget of 1,024 (B) or 1,365 (C): 12/12 on every arm, and `think_cut` never fired. The tasks are short (under 600 completion tokens); a long-chain task was not tested.
3. **The room gain is real but small:** C pushes the first sieve from turn 4 to turn 5 and removes one sieve firing per chat. B's turn 6 is the larger gain, bought with the truncation. Recall after a sieve is identical (3/8) on A and C: the sieve, not the reserve, decides what survives. B's third chat sample (8/8, no sieve) read the files differently (smaller prompts) and is treated as noise.
4. `evallib.turn` keeps only 4,000 characters of the final answer: a word count from it is wrong above ~650 words. `window-eval.py` reads the full message.

5. **C has thin headroom.** Its three natural L3 answers (7.9k, 8.3k, 8.6k characters) sit 7-15% under its ~9.25k cut: an answer of about 1,500 words is cut on C. A's cut is ~12.3k characters. A's L3 lengths were not captured (its log was overwritten by a later start and `turn()` caps the text), only its server token counts (2,022-2,164, no cut).
6. **The sieve costs the prompt cache for one or two calls, not for the rest of the chat.** Chat sample 1: A turn 4 cached 6,890 of 10,031 prompt tokens, turn 5 6,890 of 9,610, then 8,810 of 9,576 from turn 6; C the same one turn later. About 3k tokens are reprocessed on each of those calls (~10-15 s on this iGPU).

**Decision.** Ship 4,096 (C). 3,072 fails the truncation check. Limits (General 12/14 vs 14/14 is noise: P4 called the reminder twice; not an improvement): 3 samples per cell, one model, one 16k window; the gain is one turn of eight; a 1,800+ word answer is cut on C and not on A (L1 is cut on both).
