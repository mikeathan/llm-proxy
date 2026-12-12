---
subsystem: agent-loop
tags: [budget, small-window, eval, stream-counter]
result: worked
status: reference
last_reviewed: 2026-12-12
date: 2026-12-12
---

# Stream counter and shorter tool schemas: A/B on Qwen3.6 at 16,384 (2026-12-12)

Questions: (1) does counting streamed content at its real size (about 4.5 bytes per token, was 2) stop answers being cut at half their
`max_tokens` without losing the runaway-stream stop? (2) do the three shortened tool schemas (`newsroom_follow`, `schedule_reminder`,
`memory_update`, about 600 characters shorter) leave tool-calling unchanged?

**Arms** (scratch backends, one at a time, Qwen3.6 35B A3B with the registry's own arguments, `--ctx-size 16384`, reserve 4,096, 3 samples per cell):
- **A** = `main` at `10bdc95b` with the reserve of 4,096. Not rerun: it is arm C of [the reserve A/B](2026-12-12-small-window-reserve-ab.md), same model, arguments and rig.
- **B** = A plus the stream counter change (the 1.2x client margin, the 7x char cap and the continuation room rule were added after these arms, from the live length-stop check; one regression pass on the final binary is under Results) (prose 0.22, code 0.25 tokens per byte, carry between deltas, a counter per stream, char cap 5x).
- **C** = B plus the shortened schemas.

**Pass rules, written before any result was read.**
- **A to B (counter):** (1) L3 and L2 finish at least as often as A (3/3 each) and L1 (stress) is not cut earlier than A (A cut at about 9.25k
  characters); no `char_cap` line that A does not have. (2) R1-R4 12/12 within one sample, General profile pass count not lower than A (14/14).
  (3) Chat: first sieve at the same turn or later (A: turn 5), total sieve firings not higher (A: 5). (4) A looping tool-free prompt is
  stopped, by the token cut or the char cap, before 5 x `max_tokens` characters. Failing 1, 2 or 4 means do not ship the counter.
- **B to C (schemas):** General profile pass count not lower than B, R1-R4 not lower by more than one sample, chat unchanged. A case that
  fails only on C and passes on B in 2 of 3 samples is a fail.

## Results

Raw: `/tmp/ab/results` (copied to `2026-12-12-stream-counter-and-short-schemas-ab/` below). Qwen3.6 35B A3B, 16,384, 3 samples per case; General profile 3 runs x 7 cases on B and C (A had 2 runs).

| Case | A (reserve 4,096, old counter) | B (counter) | C (counter + short schemas) |
|---|---|---|---|
| L1 stress, "2,500 words" | cut 3/3 (`token budget exceeded`) | **completes 3/3** (1,976, 2,315, 2,724 words, finish `stop`) | completes 3/3 |
| L3 "1,200 words", L2 `write_file` | 3/3, 3/3 | 3/3, 3/3 | 3/3, 3/3 |
| R1-R4 (12 runs) | 12/12 | 12/12, no `think_cut` | 12/12 |
| Chat, first sieve at turn / firings in 8 turns | 5 / 5 | 5 / 5 | **6 / 3** |
| Chat recall of 8 code words | 3/8 x3 | 3/8, 3/8, 7/8 | 2/8, 3/8, 3/8 |
| General profile | 14/14 | 21/21 | 21/21 |
| `token budget exceeded`, `char_cap` lines | L1 x3, 0 | 0, 0 | 0, 0 |

**Against the rules above.** A to B: rule 1 (no new truncation) passes, and L1, the stress case, now finishes; rule 2 passes; rule 3 passes (first sieve turn 5, firings 5, same as A); rule 4 (a looping prompt is stopped before 5x `max_tokens` characters) is covered by `TestProcessStream_ClientContentCutIsABackstop` (a runaway at `max_tokens` 1,000 is cut near 4.5k bytes, never past 5k) and the live length-stop check below; **no live looping prompt was run**. B to C passes: General 21/21, reasoning and answers unchanged, and the sieve comes a turn later with fewer firings. Recall after a sieve is 2-3/8 on every arm except one B sample (7/8): it did not improve and C's 2/8 is within that noise (one sample).

**Live length-stop check (arm C's binary, one turn, "6,000-word essay", no tools).** `max_tokens` reaches the server: call 1 ended on the server's own stop (`finish_reason length`, 4,096 completion tokens, 18,360 characters = 4.48 bytes per token) with no `token budget exceeded` and no `char_cap`; the loop's bounded continuation (`lengthContinuationMax` 2, `session.go`) sent one nudge; call 2 ended on the client cut (`tokens_used 4097`, 18,618 characters, within 1.5% of the server's stop) and the answer was delivered as two parts (2,744 and 2,674 words). Two calls, no runaway. Before the change the same request was cut at about 9k characters with no continuation. **Tokenizer ratios** (bytes per token via `/tokenize`): LFM2.5 prose 3.9-4.1, Go 3.7, Cyrillic 4.9, Japanese 5.8; Qwen3.6 prose 3.9-4.1, Go 3.7-3.8, Vue/JSON 2.3, Cyrillic 8.0, Japanese 7.2. The counter over-counts text above ~4.5 bytes per token, so a non-Latin answer is still cut early (at about 68-76% of its budget on Qwen3.6 (Cyrillic 8.0 and Japanese 7.2 bytes per token against the cut at about 5.4)), better than the 25% it was.

**Limits.** Arms D and E ran on a copy of arm C's data folder (settings, registry, memory and database state), so D against E is clean and A against D is not exact (D matched A anyway). One model, one window, 3 samples; A is the earlier arm, not rerun; the General profile has no case that needs a long answer; C's chat gain is one sample set of three; the cloud counter now follows the same ratios (journal: one deepseek sample 4.98 bytes per token; no `token budget exceeded` line in production since 2026-11-20). **Speed:** same wall times on the counter fix (L2 40/44 s, L3 66/72 s, eight chat turns 119/122 s), 95 s with the short schemas; a local answer past about 3,000 words now takes up to three calls (the 6,000-word request took 355 s over two calls, about 2 minutes before as one call cut at ~9k characters); answers under about 1,500 words are one call either way. The 3,072 reserve was not retested: with the counter fixed the cut sits above the server's stop, so a smaller reserve is now a pure room-versus-answer-length trade, to be taken as its own change.

**Final binary (margin 1.2x, char cap 7x, continuation room rule), one sample:** L1 2,604 words finish `stop`, L3 1,417, L2 171 lines compiles, R1-R4 4/4, General profile 7/7, no `token budget exceeded`. The 6,000-word request: call 1 ended `length` at 4,096 tokens, one continuation, call 2 ended `length`, 'no room to continue: delivering it as it is', 5,903 words delivered over two calls in 359 s, no `char_cap`.
