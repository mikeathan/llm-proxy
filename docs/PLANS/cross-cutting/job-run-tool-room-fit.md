---
status: partial
date: 2026-12-21
last_reviewed: 2026-12-21
related_specs: [SPEC-001, SPEC-005, SPEC-008]
related_plans: [mcp-script-builds-and-tool-room, tool-schema-deferral-handoff-2026-12-20]
evidence: conv_20261221124521 (recording 20261221T124551Z_09a40793f2f23a11, rows 0, 72, 172, 312, 858), journal of llm-proxy.service 2026-12-21 12:45:51, binary v0.208.59 commit 0c7ade38; code at 0c7ade38; replay of the recorded tool list through the real stubTool (scratch test, not committed). Read 2026-12-21.
---

# A job run still reads blind on a 16k window: why ADR-0155 and ADR-0157 did not hold, and the fix

**Status: partial. Built and merged (#502, #503), deployed in binary 9c10c016 (2026-12-21 16:43); the stub limit follows the learned ratio (journal `limit_chars` 39,936 at 16:46, 36,864 at 16:17). Judged on `conv_20261221214235`: still over by 2,040 of 39,936; tight stubs (ADR-0155 amendment, 2026-12-21 evening) close it in the eval. Left: read the same line after the next deploy.** The owner approved the recommended decisions on
2026-12-21: D1 persist and snapshot the ratio, D2 stub consent-gated tools keeping their rule, D3 refuse visibly. ADR-0155 and ADR-0157 carry the amendments.

**Built:** `orchestrator.TokenRatios` (`Restore`, `OnChange`, `StubRatio`; `token_ratios_store.go` keeps it in the ledger); `toolpolicy.Job.TierOf`,
`ConsentNote`, `NamedSources`; `tierOf`/`jobDeferred`/`chooseDeferred`/`stubTool` in `assistant/tool_defer.go`; `stubLimit` on the frozen ratio; the Warn
line with `over_chars` and the job name; `newestResultReserveChars` in `shrinkHistory`; `blindTurn` in `turn_room.go`. **Left:** deploy, then one vertex
`/script` chat; read `tool schema fit` and `deferred` lines (expect `limit_chars` near 44,500 from the second chat of a model, `still_over false`); the
panel and create jobs were not run live.

## What happened
`/script` run (job `script`, inferred: the log line does not name it) on Qwen3.6 35B A3B, window 16,384, `context_budget 49152`. Both fixes ran
(journal: `decision job ... deferred 23`, then `tool schema fit | decision nothing_to_stub limit_chars 36864 fixed_chars 43109 room_chars 12000`).
23 tools (28.5k characters) stayed whole, so `over` was 43,109 + 400 + 12,000 − 36,864 = 18,645 and nothing was left to stub. The sieve then had a
target near 0 and `shrinkHistory` cut every tool result, the MCP guide and the newest result to the 256-character floor (recording: every tool
message 126 to 275 bytes). The model drafted without having seen any answer's shape.

## Causes (verified)
1. **Two budgets disagree.** `stubLimit()` (`assistant/request_size.go:74`) is fixed at the unlearned 3.0 characters a token, on purpose, so the stub
   set cannot flip between two messages of a chat (cache). `requestLimit()`, the sieve and the output room use the learned ratio (3.67 here:
   43,670 characters, 11,908 prompt tokens). ADR-0155's acceptance table assumed 3.0 only for the first chat after a restart ("judge the deploy from
   the second chat"); `stubLimit` arrived in #502 (`git log -S`), so **every chat now decides at 3.0**, and the table's pre-ratio row (room 7,258,
   `still_over`) is the normal case. At 3.0 the tools may use at most 36,864 − 400 − 12,000 − 7,324 (head 4,128 + memory reminder 3,196) = 17,140
   characters; at 3.67, 25,376.
2. **The job's "whole" set is categorical, never sized, and exempt from the window pass.** `Job.Whole` (`toolpolicy/job.go:89`) keeps the whole
   `buildFamily`, `check_setup`, `capabilities`, `jobCore`, every `source__*`, the named server's tools, and `ConsentGated` tools; the same set for
   all three jobs. `chooseDeferred` (`assistant/tool_defer.go:313`) skips `KeptOnSmallWindow || ConsentGated || keepWhole || jobKeeps`. A job run
   therefore turns the window pass off for most tools. ADR-0155's room was verified only for a run with no job; the plan's own estimate (§4.3, "9.5k
   tokens" for the job set against a 12,288 limit) already left less than one result of room. No test pins a job run at recorded sizes.
3. **The history is the sink.** `Sieve` discards `fits` (`assistant/sieve.go:48`); `shrinkHistory` cuts the newest result and the guide last but
   still cuts them; `turn_room.go` then lowers the output and thinking budgets instead of refusing (requests of 13,039 and 13,644 tokens went
   out against a 12,288 limit).

Rejected as causes: window unknown (`reconciled ... serving_ctx 16384`), path skipped, wrong unit, built-ins not stubbed (the OrderedProperties
fix is in), job missing. The draft's own faults (`args` omitted, wrong paths) are fixed separately (`mcpclient.missingRequired`, `pick.Hints`).

## Measured: what each policy leaves (replay of the 20 whole tools of recording row 0 through `stubTool`; ±100 characters)
Tools sent, and `over` against the allowance (negative = fits). Stubs already in the list: 7,963 characters.

| Policy | tools sent | over at 3.0 (allow 17,140) | over at 3.67 (allow 25,376) |
|---|---|---|---|
| as run (job set whole) | 35,830 | 18,690 | 10,454 |
| no job, window pass only (core and consent whole) | 21,487 | 4,347 | −3,889 |
| tiers, consent whole | 25,086 | 7,946 | −290 |
| tiers, consent stubbed | 21,183 | 4,043 | −4,193 |
| tiers plus `propose_panel` and `propose_mcp_read` whole | 28,510 | 11,370 | 3,134 |
| everything stubbed (floor) | 16,439 | −701 | −8,937 |

Tiers = whole: the job's Focus tool, the named server's tools and guide, `check_setup`, `read_file`, `list_directory`. **At 3.0 no policy but the
floor fits, so a sized job set alone is not enough: the budget must be right too (cause 1).** At 3.67 the tier plan fits, with consent stubbed
by 4.2k and with consent whole by 0.3k only. Already rejected by ADR-0155/0157, not reopened: dropping tools, job-tools-only, a name-only tier,
a describe-tool call, a 32k window.

## Design
1. **One budget for the stub decision, stable inside a chat.** Persist `orchestrator.TokenRatios` (data directory) so a restart keeps what a model
   measured. The stub decision reads that ratio as a **snapshot taken when the chat's first run is built and kept with the chat**, so the set cannot
   flip between two messages (the reason `stubLimit` was fixed) yet follows what the model really costs. A model never measured stays at 3.0. (D1)
2. **A sized job set in tiers, per job (`toolpolicy/job.go`).** Tier 0, never stubbed: Focus, the named server's tools and guide, `check_setup`,
   `jobCore`, a `source__x` the message names. Tier 1, whole while the room holds, stubbed largest saving first otherwise: the build tools the job
   usually follows with (script: `propose_panel`, `propose_mcp_read`; panel: `propose_script_source`; create: the family). Tier 2, ordinary window
   candidates: every other tool, including unnamed `source__*`. `chooseDeferred` exempts tier 0 only. Names stay in `job.go`, keyed by the
   `stacksdk.*Tool` constants and `JobOfTool`; servers and sources come from the message and the tool list. Consent-gated tools: (D2) stay never
   stubbed (costs ~4.0k), or are stubbed with their rule sentence taken from a `stub_note` in the built-in manifest (`tools/manifests.go`) instead of
   `firstSentence`.
3. **Never read blind.** In `shrinkHistory`, the newest tool result and an MCP guide result keep `min(len, resultCapCeiling)` (ADR-0155's 12,000
   characters of room exist for one result), which is only safe once 1 and 2 make the room. `Sieve` stops discarding `fits`: when the history cannot
   fit with that reserve, the run says so to the owner (D3: refuse the turn with a plain note and the `/script`-in-a-fresh-chat hint, or go on
   as today and log it) instead of reading shortened answers.
4. **Say it.** The job line names the job and logs the real limit (it logs 0); `nothing_to_stub` with a positive `over` and `still_over` log at Warn
   with the amount.

## Tests (Red first)
- A generated tool list at the recorded sizes (the recording is not committed, §1.4 of the companion), built through the real manifest loader:
  `TestJobScript_RecordedSizes_LeavesOneResultOfRoom` at 3.67 (fails today with `nothing_to_stub`), and at 3.0 it logs `still_over` with the amount.
- Tier 0 stays whole under pressure; tier 1 stubs largest saving first; consent stub keeps its rule sentence; no job, 32k and cloud unchanged (golden).
- `shrinkHistory` leaves the newest result and a guide at their reserve when the target is 0; `fits=false` reaches the owner.
- The persisted ratio survives a restart; the snapshot does not change between two messages of one chat; the stub set is byte-identical across turns.

## Docs to amend
ADR-0157 (the window pass leaves the job's tools whole: replace with tiers), ADR-0155 (the room for the newest result; the stub decision's ratio),
the agent-loop SPEC, the plan's §4.3 estimate, `docs/learnings/agent-loop.md`.

## Decisions for the owner
- **D1** persist the ratio and snapshot it per chat (recommended), or keep 3.0 and accept `still_over` on every chat.
- **D2** consent-gated tools: never stubbed, or stubbed with their rule kept in the manifest.
- **D3** when the history cannot fit even with the reserve: refuse the turn visibly, or run and log.

## Risks
A stubbed `propose_panel` may weaken a script-then-panel follow-up (tier 1 keeps it whole when room allows). A stored ratio is a new piece of state:
a stale or corrupt value must fall back to 3.0. The first chat of a model never measured is still over; it is logged, not hidden.
