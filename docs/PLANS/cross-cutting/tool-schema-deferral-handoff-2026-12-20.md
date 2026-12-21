---
status: partial
date: 2026-12-20
last_reviewed: 2026-12-20
related_specs: [SPEC-001, SPEC-005]
related_plans: [small-local-window-room-handoff-2026-12-11]
evidence: Journal and live llama-server on vertex 2026-12-20 (conv_20261220172612); probes in docs/learnings/agent-loop.md 2026-12-20; ADR-0155.
---

# Tool schema deferral and the cut-off tool call: handoff

**Status: partial.** First pass merged as #495 (3a6ac146). **Second pass** (conversation room, empty `length` turn, XML retry guard): branch
`fix/empty-length-turn-and-16k-conversation-room`, pushed with a PR (merge order: one change on top of 3a6ac146). **Next, in order:** (1) owner reviews
and approves ADR-0155 (still `proposed`) and merges; (2) owner deploys: `./scripts/build.sh`, match `ls -l /usr/local/bin/llm-proxy`,
`sudo install -m 0755 backend/llm-proxy /usr/local/bin/llm-proxy`, `sudo systemctl restart llm-proxy`; (3) retry "build a script over the nodeherder list
read" on the 16k Qwen (not near :36 past the hour, when Qwen is swapped out); the first chat after restart logs `still_over: true` with ~23 stubs (ratio
unlearned), judge from the second (~11 stubs, `tool schemas do not fit the window` in the journal); (4) run the eval gate. First file to open:
`backend/internal/core/assistant/tool_defer.go` (`conversationRoom`).

**2026-12-21:** both passes deployed (v0.208.57); the stubs never engaged live (no deferral line, all 46 schemas sent, conv_20261221080653). What is left here continues in [`mcp-script-builds-and-tool-room.md`](mcp-script-builds-and-tool-room.md) Phase 0 and Phase 3.

## Second pass (2026-12-20, conv_20261220212749)
The "failed again" run was on a binary started 17:23:04, before #495 (21:25:45): it had no stubs. Built: `conversationRoom` (`tool_defer.go`,
used by `fitSchemasToWindow` and `elasticMemoryCap`; gated by `toolpolicy.AtSmallestFullWindow`), `errTurnOutOfRoom` / `xmlRetryFits` /
`xmlRetryOverflow` (`stream.go`), `fixedPartFillsLimit` (`session.go`). Tests:
`overflow_turn_test.go`, three new tests in `tool_defer_test.go`. Numbers and the dynamic-loading decision: ADR-0155 "Second pass".
Checks run: `go build ./...`, `go test ./...`, `go run ./tools/check-complexity/`, `./scripts/check-agent-harness.sh`. **Not run:** `-race`
(no concurrency changed), the live retry, the eval gate.

## Built (backend/internal/core/assistant, chat)
- **Crash fix:** a `length` turn with unparseable tool arguments is dropped and answered with the shrink path (`cutOffToolCall`, `session.go`); every request is made replayable where it leaves the agent (`replayableMessages`, `request_size.go`), which also repairs stored conversations. Tests: `replayable_args_test.go`.
- **Deferral:** on a local assistant chat on the native path whose fixed part (head, memory floor, full schemas) leaves less than `hotMemoryConversationShare` of the limit, tools outside the core are sent as stubs (first description sentence, property names with type and enum), largest saving first and only as many as needed; decided once per run (`tool_defer.go`, `fitSchemasToWindow`); the hinted tool stays whole (`KeepSchemaWhole`, `chat/conversation_service.go`). Only the wire list is stubbed (`wireTools` in `prepareTurnRequest` and `measureRequest`); validation reads the full list. Tests: `tool_defer_test.go`.
- Records: ADR-0155 (proposed), SPEC-001 line and 1.23, ledger `docs/learnings/agent-loop.md`.

## Checks run / not run
Run: `go build ./...`, `go test ./...`, `-race` on the assistant package, `go run ./tools/check-complexity/`, `./scripts/check-agent-harness.sh`; live probes on vertex's llama-server (stub vs full: 345 vs 725 prompt tokens for one tool; types survive only when kept).
**Not run:** `window-eval.py` and the General-profile `prompt-eval.py` gate; a nested MCP argument through the real MCP pass-through; the prompt-cache check on turn 2 with stubs; the retry of conv_20261220172612.

## Model-level A/B (2026-12-20, complete)
A substitute for the repo eval, run against vertex's own llama-server (Qwen3.6, 16,384): the real manifest plus 13 MCP/source/script-style tools, the real `stubTool` for the non-core ones, the same prompts to a full-schema arm and a stub arm, thinking off, scored on the right first tool and valid required arguments. 12 tasks x 3 samples x 2 arms: **stubs 33/36, full schemas 32/36**; prompt 9,472 vs 10,172 tokens (synthetic set). Failures: the network task chose `get_network_info` over `network_scan` in both arms (a strict label), one full-arm device sample chose `list_integrations`. **What it shows:** no large drop in first-call tool choice or arguments. **What it does not:** multi-turn or executed calls, nested arguments through the real MCP pass-through, prompt-cache reuse, the trigger firing in a real workspace, thinking on, `window-eval.py` / `prompt-eval.py` (a second 35B model cannot be loaded: the GPU's 16 GB are full). **Traps:** the service swaps models on its own (it unloads Qwen for LFM2.5 at :36 past the hour for a newsroom job, and loads Qwen again only when an assistant chat starts); two 10k-token requests at once overflow the shared 16k cache ("Context size has been exceeded"), so never probe while a pass runs; write progress to a file, not a pipe into `tail`.
A reviewer's findings, fixed: a cut-off turn that carries a salvageable write now keeps the old salvage path; repeated cut-offs end the run with a message (`sieveState.cutOffs`); the deferral log is Info; a replayed call's arguments must be a JSON object.

## Left, in order
1. Owner: review and commit the second pass, then build, install and restart the service so the running binary has both passes (the 21:27 run did not have #495). The first run after deploy logs `tool schemas do not fit the window` with `schema_chars_full`, `schema_chars_sent`, `deferred_tools` and `still_over` (journalctl -u llm-proxy): that line is the missing per-tool measurement; expect about 11 tools deferred on the nodeherder workspace.
2. Owner: retry "build a script over the list read of nodeherder ..." on vertex, away from :36 past the hour (the service swaps Qwen for LFM2.5 then). **The first chat after the restart logs `still_over: true` with about 23 tools stubbed: expected, the token ratio is learned in memory only and starts at a conservative 3.0.** Judge from the second chat: about 11 stubbed, first request ~9.5k tokens (estimate). Only a `still_over: true` on a later chat means the next lever is the core (a larger `--ctx-size`, or stubbing part of the core).
3. Agent: a scratch server whose workspace has nodeherder (and sources) connected, so the trigger fires; run the eval gate; an empty scratch workspace compares identical requests and proves nothing.

## Traps
An empty-object stub allows no arguments; an empty property schema returns objects and arrays as strings; the 8,192-window budget (6000 in a test) takes the separate small-window path. The hinted tool name comes from `req.ToolHint` in the chat service, not the agent.

## First file to open
`backend/internal/core/assistant/tool_defer.go`.
