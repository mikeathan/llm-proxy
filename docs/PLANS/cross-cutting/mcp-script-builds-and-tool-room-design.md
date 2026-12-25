---
status: proposed
date: 2026-12-21
last_reviewed: 2026-12-21
related_specs: [SPEC-001, SPEC-005, SPEC-008]
related_plans: [mcp-script-builds-and-tool-room]
evidence: See section 1; every number was read on vertex on 2026-12-21 from the journal, the conversation API and the run recording.
---

# Script builds over MCP tools, and room in the window: design companion

**Status: proposed.** Companion of [`mcp-script-builds-and-tool-room.md`](mcp-script-builds-and-tool-room.md) (the front page with the phases).
This file holds what a new session needs so it does not redo the investigation: the evidence with exact numbers, what was ruled out, the code
map with `file:line` pointers (verified 2026-12-21 at `1e140344`), the design of each phase, the options for the owner's decisions, the test
lists and two ADR drafts. Line numbers drift: grep the symbol if a line does not match.

## 1. Evidence

### 1.1 The two runs
| | 07:19 run (`conv_20261221071936`, since deleted: "session not found") | 08:07 run (`conv_20261221080653`) |
|---|---|---|
| Binary | before #500, with #495/#499 (started 07:18:25) | v0.208.57, commit `1e140344` (started 08:03:24) |
| Model | Qwen3.6 35B A3B, `--ctx-size 16384`, MaxTokens 4096, context_budget 49152 | same |
| Turn 1 prompt | 14,094 tokens | 14,033 tokens (`ttfb_ms 44075`, cold prefill) |
| Path | guide, list_integrations, query_integration (one failed), list_integrations ×2, query_integration ×2, **propose_script_source** (over read `list`), reply | guide + list_integrations, query_integration weather + alerts, query_device ×3, query_device ×2 + query_integration, then the cut |
| End | finished; script built at 07:24:40 over the integration list, dry run "ok" | turn 5: prompt 15,563 + 819 generated = 16,382 → `finish_reason length`, `truncated = 1` in llama-server; run ended "the system prompt and tools alone are 52212 characters, over the 44940 this model's window allows" |

The journal's "critical context pressure - activating physical sieve" fired on **every** request of both runs from turn 1: the request was over its
limit before any tool ran.

### 1.2 The saved read
`GET /admin/api/mcp/servers` (2026-12-21): `nodeherder` ready, trust `allow`, `reads: [{"name":"list","tool":"list_integrations"}]`.
`list_integrations` answers `{"data":{"integrations":[{id,name,type,provider,provider_key,status,enabled,continuous,updated_at,resource_ids}]}}`:
no readings. The values the owner asked for:
- garden temperature: `query_device {"target_name":"Garden temperature","metrics":["temperature"],"aggregation":"last"}` →
  `data[0].values[0].value` (3.4 °C at 07:45Z). `target_name:"garden"` answers `{"status":"ambiguous","candidates":[...]}`.
- attic "leak" sensor: no such device. Candidates for "attic room": Attic room Light, Attic room temperature sensor, Attic alarm, Attic room power
  socket, **Attic Room Rain Sensor**, Attic air sensor, Attic smoke alarm. `target_name:"attic"` matched a device with metrics
  `duration volume battpercentage linkquality battery_low alarm melody` (a siren, not a leak sensor). Ask the owner which one they mean.
- weather alerts: `query_integration {"target_name":"alerts"}` → `data.integration.data[0].values.{status,warnings[]}` (`weather_alerts/v1`).

### 1.3 Sizes of the fixed part (recorded request 1)
System head 7,032 characters (stored part 4,114 + native tool reference + memory + memory rules). Tools 46,789 characters as JSON. Largest:
propose_panel 3,627 · propose_source 2,803 · propose_board 2,556 · newsroom_follow 2,382 · schedule_reminder 1,779 · propose_mcp_read 1,747 ·
memory_update 1,726 · propose_script_source 1,703 · network_scan 1,672 · check_setup 1,481 · source__hollyar 1,451 · source__jellyfin 1,378 ·
schedule_followup 1,355 · propose_goal 1,336 · propose_watch 1,192 · mcp__nodeherder__query_device 1,137 · draft_setup 1,107 · notify_user 1,052.
The three nodeherder tools plus its guide are 2,375 characters; the `propose_*` family is 14,859.
`fixedRequestChars` of head + tools as the agent measures it: **52,212**. Learned limit at the end: 44,940 (49,152 × 3.657 / 4); at a fresh start
36,864 (ratio default 3.0).

### 1.4 Reproducing the request offline
Fetch the recording with the admin token (GET only; `docs/guides/agent-access-to-the-running-service.md`):
`curl -s -H @<(printf 'Authorization: Bearer %s' "$LLM_PROXY_TOKEN") "http://localhost:4001/admin/api/recordings/content/workspace-1/Qwen3.6%2035B%20A3B/conv_20261221080653/20261221T080711Z_9fe25bc5088f182e/recording.jsonl"`
(the file under `/var/lib/llm-proxy/runs` is not readable by the owner's user). Line 1 is request 1: `messages[0]` is the head, `tools` the 46
tools. Recordings are pruned; if it is gone, any chat on the nodeherder workspace gives an equivalent one. For a committed test fixture, write a
small generated list instead (the recording holds the owner's data: never commit it).

### 1.5 Phase 0: what was ruled out (2026-12-21)
- Deployed code: `--version` commit `1e140344` = HEAD; `go tool objdump` shows `(*runSession).run` calling `deferToolSchemas` at `session.go:602`
  and that calling `fitSchemasToWindow`; the log string is in the binary.
- Unit replay with the recorded head and tools: `fitSchemasToWindow` defers 24 tools (`defers=true limit=36864 fixed=52212 room=12000`); through
  `Agent.Execute` 40 tools sent, 19,155 characters; through `chat.NewConversationService(...).Execute` with `ToolCallFormat:"native"`, streaming and
  non-streaming, 19,114 characters. With `ToolCallFormat:""` no tools are sent at all (XML path), so production was native.
- No Qwen call between the 08:03:24 restart and the run: the ratio was the default 3.0, so `over` was about +28k.
- `MultiToolProvider.ListTools` never returns an error; `filteredProvider`, `workspaceProvider`, `delegatingProvider` pass errors only from it.
- Strategy is react (`loop_strategy.go:132`); nothing calls `run()` twice; `a.deferred` is set only in `fitSchemasToWindow` and cleared at run exit.
- `fixedPartFillsLimit` measured 52,212 with the wire list (`measureRequest` applies `wireTools`), so `a.deferred` was empty at turn 5 too.
**Not yet checked:** the real `run.ResolveOptions` with the app's `ModelConfig` (`internal/app/bootstrap.go:654`, from `Runtime.ListModels`),
whether `UseNativeTools` comes from `cfg.ToolCallFormat` there (the serving reconcile clears it: `internal/core/llm/serving_fingerprint.go:150`)
or from somewhere that leaves `a.config.UseNativeTools` false while the request still carries tools; hot memory and `MemorySnapshot`; `Profile`
fields of the workspace's default profile. Phase 0's per-exit log answers this without guessing.

### 1.6 The thinking budget (correction)
llama.cpp at `017c3a785` reads `thinking_budget_tokens` (`tools/server/server-common.cpp:1687`) and enforces it when the template has thinking end
tags. The 08:08 turn: 1,623 completion tokens with 6,046 reasoning characters, 182 content, 3 calls: reasoning ≈ 1,400 tokens for 1,365 asked.
`ReasoningBudgetExceeded` (`backend/internal/core/assistant/agent.go:148`) flags `chars > budget*4`, i.e. 5,460 characters: a false positive at
4.3 characters per token. The client-side cut (`stream_run.go:228`, `interceptorReasoningFactor = 3`) is a backstop at about 8k characters.

## 2. Code map (verified at `1e140344`)

Agent loop (`backend/internal/core/assistant/`):
- `session.go:596` `run()`; `:602` `deferToolSchemas`; `:300` `fixedPartFillsLimit`; `executeTurn` at `:905` lists tools per turn and runs the
  physical sieve when `size.over()`.
- `tool_defer.go`: `wireTools` :27, `stubTool` :45, `fitSchemasToWindow` :135, `chooseDeferred` :155, `KeepSchemaWhole` :189, `defersSchemas`
  :194, `conversationRoom` :203, `deferToolSchemas` :232.
- `request_size.go`: `fitToolsToWindow` :44 (8k core list), `requestLimit` :58, `measureRequest` :73, `adoptReportedWindow` :312 (lowers budget and cap
  after an overflow), `lowerThinkBudgetToOutputCap` :335 (re-derives the think budget from the cap).
- `stream.go`: `prepareTurnRequest` :376 (every tier builds its request here), `buildChatRequest` :100, `xmlRetryFits`, `errTurnOutOfRoom`.
- `stream_run.go:213` `interceptorContentBudget`, `:228` `interceptorReasoningBudget`.
- `agent.go:672` `NewAgent` (`useNative` :680, `fitToolsToWindow` :750), `:596` `ApplyModelConfig` (`ToolCallFormat=="native"` → native :631),
  `:771` `Execute`, `:861` `rebuildToolCache`.
- `toolpolicy/small_window.go`: `IsSmallWindow`, `AtSmallestFullWindow`, `KeptOnSmallWindow`, `SmallWindowCategories`.
- `toolpolicy/tool_availability.go:40` `ResolveForScope`.
Chat (`backend/internal/core/chat/`): `conversation_service.go:82` model and native flag, `:112` `NewAgent`, `:122` `toolHintFor`, `:123`
`KeepSchemaWhole`, `:270` `resolveModelConfig`, `:469` `agentOptions` → `run.ResolveOptions` (`backend/internal/core/run/options.go:53`).
Budget: `backend/internal/core/orchestrator/token_ratios.go` (default 3.0, blend 0.5, in memory only), `budget_policy.go:47`
`LocalCharsPerToken = 4.0`.
Scripts (`stacks/agents/`): `scripts.go` tool text :92, schema :98, `proposeScript` :424, `proposeTarget` :460, `mcpTarget` :487,
`mcpScriptShape` :322, `savedScriptInput` :183, `mcpReadInput` :192, `callScript` :374, `scriptSave` :632, `scriptsSave` :646,
`checkScriptSave` :932, `savedScript` :52 (`SourceKind`, `Read`). `propose_mcp_read.go` (draft, try once, `readingOfDraft` checks fields).
Routes and step-up: `stacks/agents/agents.go:104` (panel save/preview are `AccessStepUp`; `POST /admin/api/scripts` is not).
Panels: `stacks/agents/panels_routes.go:326` `proposePanelDescription`, `:335` schema (pieces name an MCP tool and `args` directly).
Builder (`backend/internal/core/scriptbuild/build.go`): `Config.Drawable` :154, `FailureCannot` :66, `View.Reason` :172; app wiring
`backend/internal/app/stack_model.go:166` `newScriptBuilds`, `scriptBuildOutput = 12000`. SDK: `stacks/sdk/ports.go:924` `ScriptBuildRequest`.
Frontend: `frontend/src/composables/assistant/useScriptDrafts.ts` (script card), `useMcpReadDrafts.ts` (read card).

## 3. Decisions for the owner

**D1 — how a script gets its MCP data.**
(a) *Recommended:* inline calls discovered by the model (Phase 2), approved by a step-up Save of the script. Matches the owner's expectation and the
panel gate exactly (ADR-0154 already says "the panel gate, unchanged": a panel piece is a tool plus fixed arguments approved by a step-up save).
Cost: script save becomes step-up for scripts with calls (one passphrase prompt, held 15 minutes per ADR-0150).
(b) Keep saved reads, but have the script card save the drafted reads and the script together in one step-up action. Fewer schema changes, but two
stored objects per script and read names the owner never chose.
(c) Auto-discovery without the model (list a server's tools and save reads for the ones without required arguments). Rejected: the values the
owner wants come from tools with required arguments (`target_name`); only the request says which device.

**D2 — tool lists by job.** (a) *Recommended:* job tools whole, all other tools as stubs, every provider, fixed per run. Nothing becomes
unreachable; the A/B of 2026-12-20 (ADR-0155) showed stubs 33/36 vs full 32/36 on first-call choice. (b) Job tools only: smallest request, but a
need outside the job gets "I can't" (ADR-0107 amendment's objection). (c) Leave the list, rely on measured stubs (ADR-0155) only: local only, and
Phase 0 shows it is not reliable yet.

**D3 — finding the job of a typed message.** (a) Menu pick only (ADR-0153 hint): deterministic, but typed messages (as both failing runs were) get
nothing. (b) *Recommended second step:* a one-shot router call on the same model, no tools, a fixed list of jobs (`build`, `network`, `files`,
`reminders`, `none`), answer one word; cost one short call (≈ 500 prompt tokens), run once per run, failure → `none`. Agnostic. Measure its latency on
vertex before turning it on by default. (c) Lexical match ("script", "panel", "board", "dashboard"): cheap but brittle, and English only.
Whatever is picked, the named MCP server (a configured server's name appearing in the message) is added to the build job's family.

## 4. Designs

### 4.1 Phase 1: the room guard
- Where: one function used by `executeTurn` (before `computeNextResponse`) and by the run start: `turnRoom(prepared request estimate)` →
  `(maxTokens, thinkBudget, refuse error)`.
- Window: local = serving context (already reconciled from the running server: "reconciled local model serving context"); cloud = the model's
  context length from metadata when known, else no guard (today's behaviour). Never the cloud cost allowance.
- Rule: `room = window − estimate(prompt)` using the learned ratio (`requestLimit` maths). If `room < minOutput` after the sieves, return
  `ErrPromptTooLarge` with the existing fixed-part wording **before sending**. If `room < MaxTokens`, send `max_tokens = room` and lower the think
  budget proportionally for this request only (do not mutate `a.config`; the next turn recomputes).
- `minOutput`: enough for one tool call plus a short thought; start at 1,024 tokens, a named constant with a comment citing this run.
- False warning: `ReasoningBudgetExceeded(chars, budget)` → compare with the model's learned ratio × 1.25 (or drop the Warn to Debug and keep the
  client cut as the guard). Test with the recorded numbers (6,046 chars, 1,365 budget → not exceeded).
- Tests: turn-1 refusal when fixed part > window − minOutput (no request sent); lowered `max_tokens` on the wire when room is short; unchanged
  request when room ≥ MaxTokens; cloud with unknown context length unchanged.

### 4.2 Phase 2: scripts over discovered MCP calls
Schema addition to `proposeScriptSchema` (keep `source`/`read` for HTTP and saved reads):
```json
"calls": {"type":"array","minItems":1,"maxItems":4,"items":{"type":"object","required":["name","server","tool","fields"],"properties":{
  "name":{"type":"string","description":"short key for this input, lower-case"},
  "server":{"type":"string"}, "tool":{"type":"string"}, "args":{"type":"object"},
  "fields":{"type":"array","minItems":1,"maxItems":8,"items":{"type":"object","required":["label","path"],"properties":{
     "label":{"type":"string"},"path":{"type":"string"},"unit":{"type":"string"}}}}}}}
```
`source` becomes optional when `calls` is given (exactly one of the two). Flow in `proposeScript`:
1. Validate each call: server listed, enabled, `TrustAllow` (reuse `readTarget`'s checks without the "already has a read" rule); tool name valid;
   names unique; `args` an object.
2. Call each once through `t.pool.CallRead` (the same path a saved read uses, `mcpReadInput`); refuse with the server's words on error.
3. `readingOfDraft`-style check per call: every field present (`sources.ReadingOf(...).Dry`); a missing field refuses with the answer's top keys.
4. Input to the builder: `{"<name>": <raw answer>, ...}` (each answer is already raw JSON, under the 1 MiB cap; cap the sum too). `Hint`: one
   line per call from its fields (reuse `readHint`).
5. Card: `scriptCard` gains `Calls` (server, tool, args, fields per call) so the owner sees the exact calls they approve.
Saving (`scriptsSave`, `checkScriptSave`): a build started with calls saves `savedScript{SourceKind:"mcp-calls", Inputs:[...]}`; the route
`POST /admin/api/scripts` becomes `AccessStepUp` **for every save** (simplest correct rule; a save without calls is rare enough), or split the route
(`/admin/api/scripts/with-calls`) if the owner wants HTTP-only saves to stay ordinary writes. Running (`savedScriptInput`): call each input and join
in the same order; a failed call fails the run with its words (same as `mcpReadInput`).
Prompt text (all in `prompts/templates.go` if it lives in backend; the stack's tool descriptions live in `stacks/agents` as today):
`propose_script_source` says: "For an MCP server, read its guide and try the calls you need, then pass them as calls with the fields you read;
no saved read is needed. Only picking values needs no script: use propose_panel." Keep under `stacksdk.MaxDynamicToolDescription`.
Capabilities menu (`Service.ScriptReads`, slice 4 of #491): an Allow MCP server is a script target even with no saved read; the line "MCP servers
with no saved read" goes away.
Tests (TDD order): schema accepts calls and refuses both/neither; a call on a non-Allow server refused; a server error passes its words; a missing
field refused before `StartBuild` (assert the build port was not called); joined input shape; card carries the calls; save is step-up (route
table test); a saved script with calls runs both calls and passes the joined input; an old saved script (HTTP, MCP read) loads and runs unchanged;
frontend card shows the calls and asks the passphrase (Vitest), `npm run test:visual` if the card's look changes.

### 4.3 Phase 3: job tool sets
- `toolpolicy.Job` type (`""`, `build`, ...) and `ForJob(base Provider, job Job, servers []string) Provider` wrapping the provider like
  `SmallWindowTools`: lists every tool; `Whole(name)` says which travel whole. The agent's `wireTools` stubs the rest (reuse `stubTool`; keep
  validation on the full list, as ADR-0155 does).
- Decided in `NewAgent` (or by the chat service before `Execute`, next to `KeepSchemaWhole`), never mid-run.
- Job `build` family: `propose_panel`, `propose_board`, `propose_script_source`, `propose_mcp_read`, `propose_source`, `propose_watch`,
  `check_setup`, `capabilities`, `source__*`, and `mcp_guide__<s>` + `mcp__<s>__*` for each server `s` named in the message (all Allow servers if
  none is named). Core = `KeptOnSmallWindow`.
- Estimate for the recorded workspace with job `build`, nodeherder named: whole = core (≈ 9k chars) + build family (≈ 17k) + nodeherder (2.4k);
  stubs for the other ≈ 20 tools (≈ 3k) → ≈ 31k characters of tools + 7k head ≈ 9.5k tokens at 4.0. Measure with `/tokenize` on vertex.
- Interplay with ADR-0155: run the measured deferral after the job choice, over what is still whole; on a big window nothing more is stubbed.
- Prompt cache: the list and stubs are fixed per run, so turns 2..n reuse the prefix (check `reused_pct` in "llm call usage").
- Tests: hint `propose_script_source` → job build, family whole, others stubbed, on a local and a cloud config; no job → request unchanged;
  validation of a stubbed tool's call uses the full schema (existing `TestExecute_DeferredSchemasOnTheWireFullSchemasForValidation` pattern);
  router (if D3 b) answer parsing, timeout → `none`, never adds a tool the run is not shown.

### 4.4 Phase 0 log line
One line per decision, Info, fixed words: `tool schema fit` with `decision` ∈ {`deferred`, `fits`, `not_local`, `not_chat`, `small_window`,
`not_native`, `no_budget`, `list_error`, `no_run`} and `limit_chars`, `fixed_chars`, `room_chars`, `tools`. Keep it for good: it is the per-run
measurement ADR-0155 asked for.

## 5. ADR drafts (file them as `proposed` when the phase starts)

**ADR-0156 — A script over MCP takes the calls the model found, approved by a step-up save.** Context: §1.2, owner's words "I don't need to add reads
anymore and it would be discovered automatically", ADR-0154. Decision: §4.2; amends ADR-0154 item 1 (a saved read is no longer the only eligible
call); saving a script with calls is step-up (ADR-0150 rule: whatever chooses an MCP tool's arguments). Rejected: D1 (b), (c). Consequences:
existing scripts unchanged; `propose_mcp_read` kept; a script may join up to four answers.

**ADR-0157 — The job of a run decides which tool schemas travel whole, for every provider.** Context: §1.3, ADR-0107 amendment ("reopen when a run on
vertex hits the context limit"), ADR-0155. Decision: §4.3 with D2/D3 as chosen. Rejected: mid-run loading (ADR-0107: cache and round trips), job
tools only (unreachable tools), local-only measurement as the main mechanism (not agnostic; Phase 0). Consequences: smaller requests on cloud too;
one router call per typed run if D3 (b).

## 6. Traps
- The service swaps Qwen for LFM2.5 at :36 past the hour (newsroom); a script build also runs on the owner's chosen model in the background lane and
  yields to chat (`scriptBuildAdmit`). Do not judge a run started near :36.
- Two large requests at once overflow llama-server's shared 16k cache; never probe vertex while a run is going.
- The first chat after a restart estimates at ratio 3.0; judge window behaviour from the second.
- Recordings and conversations hold the owner's data: read them through the admin API, never commit them.
- A step-up route answers the agent token with 403 "this action needs the passphrase": live checks of saves are the owner's.
