---
id: ADR-0155
title: The tools a run offers are fitted to its window by measurement, when the run is built
status: proposed
date: 2026-12-20
subsystems: [agent-loop, mcp]
supersedes:
superseded_by:
---

# ADR-0155: The tools a run offers are fitted to its window by measurement, when the run is built

## Context
conv_20261220172612 (vertex, Qwen3.6 35B, `--ctx-size 16384`): the first request of "build a script over the nodeherder list read" was
14,103 prompt tokens, so the model had about 1.5k tokens left (14,912 prompt + 1,472 completion = 16,384). It ran out of room inside a tool
call; the cut-off call stayed in the history and every later request answered HTTP 500 (fixed separately: a cut-off call is dropped and
every request is made replayable). The sieve fired on the very first request, but it can only cut conversation, and there was none.
The fixed part of a request (system head, memory, the offered tool schemas) has no budget and no way to shrink; it grows with the
owner's setup. Measured: vertex "hi" 10,004 tokens on 2026-12-04, 14,103 now; built-in tools 30 / 22.5k chars then, 37 / 28.6k now;
the rest (~2k tokens) is the workspace's own MCP, source and script tools, unmeasured. No commit of 2026-12-19/20 added a schema.
`toolpolicy.IsSmallWindow` trims by a window threshold (below 16,384 only), so a 16k window keeps every tool, and when it does trim it
drops every MCP and stack tool.

## Decision (proposed, revised 2026-12-20 after a verification pass)
Fit the offered tools to the window by measurement at the start of each run (`deferToolSchemas` in `run()`, `tool_defer.go`; the small-window trim `fitToolsToWindow` is still decided when the agent is built), keeping every tool
reachable. Industry practice agrees: a hosted tool-search API keeps deferred tools out of the cached prefix and adds a discovered
definition to the conversation, not the tool list (its published tool-search documentation); a coding-agent CLI defers MCP tools by
default and its opt-in auto mode defers past a share of the window; all keep a small core loaded and cost one extra round trip.
llama.cpp renders the tools array into the head of the prompt, so changing it mid-run costs a full prefill (44.6 s for 14k tokens on
vertex); the list is therefore decided once, at build, and stays byte-identical every turn.

1. **Trigger (local workloads only):** measure the fixed part with `fixedRequestChars` (system head as the turn prepares it, memory floor,
   offered schemas) and defer when it plus the conversation room (`conversationRoom`) exceeds the request limit. `max_tokens` is
   not added: the local `ContextBudget` is already the window minus the output reserve (`budget_policy.go`), so the thinking budget
   (a third of `max_tokens`) is already reserved and is not counted twice. Below it the request is byte-identical to today's (golden test).
   **Revised 2026-12-20 (second pass):** the room was the 4% share (`hotMemoryConversationShare`, ~1.9k characters on a 16k window); it is now
   at least one tool result at its ceiling (`resultCapCeiling`, 12,000 characters, ~3.1k tokens at Qwen's 3.91) on the smallest window that keeps
   every tool (`toolpolicy.AtSmallestFullWindow`, 16,384 tokens), and the memory cap leaves the same room (`elasticMemoryChars` takes it), so
   memory cannot take back what the stubs freed. Runs that may not stub, and larger windows, keep the 4% share: at 32k with this workspace's
   sizes and the default 3.0 ratio the floor would have cut memory from 6,000 to ~1.5k characters (golden test), which the task's
   "8k and 32k+ unchanged" constraint rules out. The window is read back from the budget and `max_tokens`, so a 16k window with another output
   cap keeps the floor too.
2. **Core stays whole:** the tools `KeptOnSmallWindow` keeps, plus any tool the request names (`ToolHintNote`, ADR-0153).
3. **Everything else is a stub in the same array:** name, the first description sentence, and a schema that keeps only the property
   names with their `type`, e.g. `{"type":"object","properties":{"path":{"type":"string"},"max_lines":{"type":"integer"}},"required":["path"]}`.
   **Measured on vertex's llama-server (2026-12-20):** with empty property schemas an object and an array argument came back as strings; with
   `type` kept they came back as an object and an array, booleans and integers intact, at 345 prompt tokens against 725 for the full schema. **Verified on vertex's llama-server
   (Qwen3.6, build 017c3a785):** the template is Qwen3-Coder XML and its grammar is built from literal `<parameter=NAME>` rules, one
   per property (`common/parsers/qwen3-coder.cpp:119-176`). A stub with `{"type":"object"}` or empty `properties` allows no arguments
   and returned `{}` even after the error named the shape, so it cannot work; the names-only form returned correct, typed arguments.
4. **Two lists, held explicitly:** the list that is sent (stubs) and the full list. Everything that reads parameters uses the full
   list: `validateToolArgs` (`tool_exec.go:376`, plan path 625/664) would otherwise find no `required` and run a bad call;
   `rebuildToolCache` (`agent.go:858`), `formatToolParameters` (`templates.go:802`) and `delegate.go:53` likewise. Name-only readers
   (`next_steps.go:82`, `ShownToolsFrom`, `ValidateToolCall`) are safe on either. `hot_memory.go:88` measures the sent list.
6. **An empty turn cut by `length` is an overflow, and the XML retry must fit** (second pass): a turn with no text and no call that ends on
   `length` while the request is over its limit goes to the context-size recovery (`errTurnOutOfRoom`), not the XML retry. The XML retry renders
   every full schema as a manual (69,837 characters, 17,551 tokens in the recorded run), so it is skipped when over the limit (`xmlRetryFits`), and
   a size rejection of it becomes the stuck signal (`xmlRetryOverflow`) instead of a non-streaming resend whose counts reached
   `shrinkToReportedWindow` and ended the run with a false `ErrPromptTooLarge`. When the head and the tools alone are over the limit, no sieve
   can make room, and the run ends at once with an honest `ErrPromptTooLarge` (`fixedPartFillsLimit`) instead of three more thinking turns and
   "stuck in reasoning loop". Cloud runs are untouched by all of this (their budget is a cost allowance).
5. When even core + stubs do not fit, the run goes on as it does today and the log line says `still_over` (a failure at build would turn a chat
   that mostly works into one that never starts); log once per run the kept and deferred tool names, each
   schema size, head and memory size (this also finds the unmeasured ~2k tokens). Automations are never trimmed; the 8k path is unchanged.

## Second pass (2026-12-20, conv_20261220212749)
**The failing run was on a binary without this ADR.** The service process started at 17:23:04; #495 (this ADR) was committed at 21:25:45
and the run started at 21:27:58. The recorded request carried all 46 schemas whole (45,160 characters as Go marshals them; `propose_panel`
3,627) and the journal has no `tool schemas do not fit the window` line. Chain: first request 14,094 tokens over a 12,288-token prompt limit,
so the sieve cut every tool result to ~300 characters; call 4 was 15,344 prompt tokens and the model thought 1,040 tokens until the window
ended (`finish_reason length`, no text, no call); the XML retry (17,551 tokens) was rejected, re-sent non-streaming, rejected again, and the
shrinker sized the native history from the XML request's counts and ended the run as too large.

Measured on the recorded tool list through the real code path (scratch test over this package with `go test -overlay`: the recorded head
without its memory block, 6,886 characters, and question, 1,150; `newRunSession`, `deferToolSchemas`, `elasticMemoryCap`, then the first
request measured with memory at its cap; hinted `propose_script_source` kept whole; ratio 3.91 learned, limit 48,046). Token figures are
characters divided by the ratio, not server counts:

| | stubbed | schemas sent | memory cap | first request | room for the conversation (incl. the question) |
|---|---|---|---|---|---|
| recorded run (no ADR) | 0 | 45,160 | — | 14,094 tokens (server) | none: over the 12,288-token prompt limit |
| first pass (4% room) | 3 | 37,873 | 1,348 | ~12,090 tokens | 1,921 chars (~490 tokens) |
| second pass | 11 | 28,105 | 1,037 | ~9,510 tokens | 12,000 chars (~3,070 tokens; ~2,775 after the question) |
| second pass, before the ratio is learned (3.0, limit 36,864) | 23 | 22,302 | 400 | — | 7,258 chars, `still_over` |
| 32k window, either ratio | 0 | 45,160 | 6,000 | unchanged | unchanged |

No core tool and not the hinted tool were stubbed at 3.91. Before the service has learned the model's ratio (the first run after a restart)
the estimate is conservative and every non-core tool is stubbed but the room is still short of the floor. Learned ratios live in memory
only (`orchestrator.TokenRatios`), so **the first chat after every restart logs `still_over: true` with about 23 tools stubbed**; its real
request is about 30.8k characters, ~7.9k tokens at 3.91. Judge the deploy from the second chat (about 11 stubbed).

**Dynamic loading, decided against again with these numbers.** Changing the tools array mid-run re-prefills the whole prompt (44.5 s for
14k tokens on vertex, `ttfb_ms 44529` on this run's first call) and ADR-0107 rejected it. Two further generic steps were weighed: a one-line,
name-only tier for tools the request does not hint (the room is already met at the learned ratio, and the Qwen3-Coder grammar needs
the property names, so it cannot go below the current stub), and a "describe this tool" call that returns the full schema in a tool result
(keeps the prefix byte-stable, costs one round trip per tool). Neither is built: the fixed-per-run stub list already leaves one result of
room on the recorded list with the core and the hinted tool whole, and the remaining saving (a shorter stub) is bounded by the grammar. Revisit only with a run whose log line says `still_over: true` after the ratio is learned (the first run after a restart estimates at 3.0 and may say it).

## Gate (status 2026-12-20: not complete)
Run: a model-level A/B on vertex's Qwen3.6 (12 tasks x 3 samples, first call only, thinking off): stubs 33/36, full 32/36, no stub-specific
failure (a small eval: it can only show a large drop). **Not run:** the items below marked open.
- Open: scratch server (traps: `docs/learnings/agent-loop.md` 2026-12-11): full vs names-only vs core-only token counts via `/apply-template`
  and `/tokenize`; turn 2 served from the prompt cache; a nested object and an array argument on a stub come back as JSON, not a string;
  an MCP tool call through a stub passes its arguments (not yet opened).
- Done: tests first: golden request below the trigger; 16k at this workspace's sizes gets stubs; 8k and 32k unchanged; a stub called with
  a missing required argument is rejected from the full schemas; a hint-named tool is whole.
- Open: `window-eval.py` and the General-profile `prompt-eval.py`, 3 samples per arm, pass count not below baseline.
- Done (second pass): tests first, each seen failing before the fix: `TestEmptyLengthTurnOverTheLimit_IsAnOverflowNotAnXMLRetry`,
  `TestXMLRetry_RefusedWhenItsRequestIsOverTheLimit`, `TestXMLRetryOverflow_NeverEndsTheRunAsPromptTooLarge` (reproduced the production
  error), `TestFitSchemasToWindow_LeavesRoomForOneToolResult`, `TestFirstRequest_MemoryLeavesTheRoomTheStubsMade`; golden
  `TestConversationRoom_OtherWindowsAndRunsAreUnchanged` (32k, cloud, automation, XML, 8k core list),
  `TestConversationRoom_A32kWindowAtTheRecordedSizesIsUnchanged` (failed before the window gate) and the existing 8k first-request tests;
  `TestEmptyLengthTurn_FixedPartOverTheLimitEndsAsPromptTooLarge`, `TestConversationRoom_A16kWindowWithAnotherOutputCapKeepsTheFloor`.
- Open: the retry of "build a script over the list read of nodeherder ..." on a binary with both passes deployed.

## Amendment 2026-12-21: one measured budget, and the newest result is not a fragment (conv_20261221124521)
- **The stub decision reads the measured ratio.** It was fixed at the unlearned 3.0 for every chat (#502, to keep the prompt cache stable), where this ADR
  assumed that only for the first chat after a restart; the model measures 3.67 here, so the tools were judged against 36,864 characters instead of ~45,000.
  `orchestrator.TokenRatios` now keeps what a model measured across restarts (the ledger's `entity_metadata`), and `StubRatio(chat, model)` reads it down to a
  step of 0.125 and **freezes it for the chat on its first read**, so the set cannot flip between two messages of a chat. A model never measured stays at 3.0.
- **The newest tool result keeps 4,000 characters** (`newestResultReserveChars`) when the history is made to fit; older results, the head and everything else
  still give to the 256-character floor. When even that does not fit and the chat may stub schemas and its model is measured, `blindTurn` refuses the turn with
  `ErrPromptTooLarge` and says to start the job in a fresh chat, instead of sending fragments of every answer. A model never measured is not refused.
- A decision that leaves the conversation short of its room logs at Warn with `over_chars`; the job line names the job and logs the limit it measured against.
- Owner approval 2026-12-21: persist and snapshot the ratio (D1), refuse visibly (D3).

## Amendment 2026-12-21 (evening): a known window, not a local one, and a last step when the stubs do not fit (conv_20261221214235)
The live `/script` run on the 16k model was still 2,040 characters short with all 35 stubs, and none of this applied to a cloud model.
- **The rule is "the window is known", not "the model is local".** `AgentOptions.WindowTokens` is the window a cloud provider publishes
  (`orchestrator.ContextWindow`; 0 when only a tier guess exists). With it a cloud chat's schemas are fitted (`stubLimit`), its history allowance gives up
  what the tools take (`requestSize.held`), its output cap is lowered to the room, and its token ratio is measured. A cloud window that is unknown or roomy
  sends the request it sent before (`TestCloudWindow_*`). A cloud turn is never refused on an estimate: a published window is a catalogue's word, so the
  provider's own rejection decides.
- **A rejection with counts is answered in one step on any provider** (`shrinkToReportedWindow`), and the window it names is used from then on. The counts
  leave out the answer's allowance that OpenAI and OpenRouter add to "requested", and Anthropic's `input + max_tokens > window` wording is read.
- **Tight stubs.** When every stub together does not fit, stubs give up the shape inside lists and objects and keep 100 characters of description
  (`tightStub`), tools outside the job first, only as many as needed. Names, top-level types, enums, required lists and consent rules stay. The recorded
  run then has 12,590 characters of room instead of about 9,960.
- **The eval.** `tool_room_eval_test.go` runs seven kinds of model (local and cloud, 16k to 128k, measured or not) over the real manifests and the real
  drafting tools (`stacks/agents/testdata/prompt-tools.json`, kept current by a test), and holds the room left, that no tool or argument is lost, that the
  job's own tools are whole, and that the bytes do not change between turns. Character budgets fail a tool that grows. Reverting any of four past fixes
  fails it.

## Open decisions for the owner
None left from the first draft (nothing is dropped; the conversation share is `hotMemoryConversationShare`). Owner approval is still
needed to build, because this amends ADR-0107 and the agent-loop SPEC.

## Alternatives considered
- **Raise the small-window cutoff past 16,384** — drops weather, agenda and newsroom tools on every 16k chat, and removes MCP tools too.
- **Per-task tool sets** — needs a request classifier; ADR-0107's amendment already rejected per-profile sets ("I can't" answers).
- **On-demand schema loading** — ADR-0107; the tool list changes mid-run (a stub keeps it fixed). The hosted mechanism needs the API to expand a reference into the conversation; llama.cpp has no such step.
- **Empty-object stubs** — rejected: the Qwen3-Coder grammar allows no arguments for them (verified).
- **Drop tools** — makes them unreachable, the "I can't" answers ADR-0107 rejected.
- **A larger `--ctx-size`** — 32768 was ruled out on 2026-12-11 (the machine will not take it); config only, no code.

## Consequences
Amends ADR-0107 (still proposed) and the agent-loop SPEC small-window rule. Test first: 8k unchanged, 16k at this workspace's sizes trims,
32k unchanged; deterministic order; a run that cannot fit fails at build.

## Links
`docs/learnings/agent-loop.md` 2026-12-20; ADR-0107; `backend/internal/core/assistant/request_size.go`; `toolpolicy/small_window.go`.
