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
   offered schemas) and defer when it plus the conversation room (`hotMemoryConversationShare`) exceeds the request limit. `max_tokens` is
   not added: the local `ContextBudget` is already the window minus the output reserve (`budget_policy.go`). Below it the request is
   byte-identical to today's (golden test).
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
5. When even core + stubs do not fit, the run goes on as it does today and the log line says `still_over` (a failure at build would turn a chat
   that mostly works into one that never starts); log once per run the kept and deferred tool names, each
   schema size, head and memory size (this also finds the unmeasured ~2k tokens). Automations are never trimmed; the 8k path is unchanged.

## Gate (status 2026-12-20: not complete)
Run: a model-level A/B on vertex's Qwen3.6 (12 tasks x 3 samples, first call only, thinking off): stubs 33/36, full 32/36, no stub-specific
failure (a small eval: it can only show a large drop). **Not run:** the items below marked open.
- Open: scratch server (traps: `docs/learnings/agent-loop.md` 2026-12-11): full vs names-only vs core-only token counts via `/apply-template`
  and `/tokenize`; turn 2 served from the prompt cache; a nested object and an array argument on a stub come back as JSON, not a string;
  an MCP tool call through a stub passes its arguments (not yet opened).
- Done: tests first: golden request below the trigger; 16k at this workspace's sizes gets stubs; 8k and 32k unchanged; a stub called with
  a missing required argument is rejected from the full schemas; a hint-named tool is whole.
- Open: `window-eval.py` and the General-profile `prompt-eval.py`, 3 samples per arm, pass count not below baseline.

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
