---
id: SPEC-001
title: Agent Loop
version: "1.33"
status: stable
last_updated: 2026-12-24
constitution_references: [II.4, II.5, II.6, II.7, II.8, II.10]
related_specs: [SPEC-002, SPEC-004, SPEC-005]
supersedes:
---

# SPEC: Agent Loop

## Changelog

- **1.33 (2026-12-24)** — **A shell that closes stops the background programs it started.** This page already promised no orphans, but `Cleanup` ended only bash. It now stops the whole process group (Cleanup Sequence; SPEC-006 1.16).
- **1.32 (2026-12-23)** — ADR-0177: **a run never ends on a card that is not there.** The run notes from the tools' results whether a drafting tool made a card (`draft_outcome.go`). In a web chat, a run that tried to draft, made none and is about to answer is told so once; if it still ends so, the service adds a fixed line under the answer. A stack tool's arguments are sent to the model with the required ones first and the rest in the order its author wrote them (`models.OrderedSchema`); those of an MCP server, whose order is lost on the way, stay by name. **A panel does not depend on the model** (`draft_finish.go`, `panel_request.go`): in a web chat, a message that orders a new panel or board, or a `/panel` run, is given to `propose_panel` with the owner's words before the first request to the model. A card or a question there ends the run with no model call; otherwise the result, with what fits the words, stays in the history for the model. A message right after such a card that asks for less of it ("show only …", `asksForLess`) is given the same way, with the words behind the card. After two refused drafts, a stopped drafting tool, four calls of other tools in a row that fail or answer what was answered before (`maxIdleReads`), or any end of the run without a card, the same call is made once more and the run ends on the card, on a question (recorded as the `ask_owner` step its buttons are drawn from, only where the profile may ask), or on the fixed line. Under a model's answer to a run that drafted a panel the service says that it is on its card. A `memory_update` about a panel drafted in the run is answered without being run, unless the owner asked to remember.
- **1.31 (2026-12-23)** — ADR-0176: **`ask_owner` ends the turn with a question.** One question and 2 to 6 choices (`owner_question.go`); offered in a chat whose profile may ask, never in an unattended run, a plan or on an 8,192-token window. The question and its choices are the run's final message, the calls after it in the batch are answered as not executed, no next steps are offered, and the owner's next message is the reply. A call that cannot be shown is refused as invalid arguments and the model asks again.
- **1.30 (2026-12-23)** — ADR-0173: **a call that can mean one thing is repaired before anything reads it.** `validateToolArgs` reads every tool's arguments against its own schema (`stacksdk.RepairArgs`, additive): a value sent as text, one item for a list, a list of one for its item, a number where text is wanted, an allowed value in another case, null for an optional value. Two readings, or an argument that names a path, a command, an address or a tool, stay as sent. The guardrails and the tool get the repaired call; the log names the fields (`tool arguments repaired`), never a value. Every missing or empty required argument is named at once.
- **1.29 (2026-12-23)** — ADR-0170: **the failure limit falls on the tool that fails.** In a chat three failures in a row stop that tool until another one succeeds; six in a row across tools end the run's tools; automations are unchanged. A call's arguments are repaired before the tool runs, not only for the check (a call with unescaped quotes passed the check and then failed in the tool). A call with no arguments is told which one is missing, not that its text was too long. A tool name that is not offered is answered with the closest ones that are. A failed command's output ends with how it failed. A call that was skipped because an earlier one of its turn failed, made again, is not a duplicate. A failed read of an outside tool leaves the step's other reads running (ADR-0171).
- **1.28 (2026-12-22)** — ADR-0157 amendment: a run may carry the job `widget` (`/widget`): `propose_widget` travels whole and `propose_panel` follows it. A capability picked from the menu keeps naming its tool when the message goes out through a slash command.
- **1.27 (2026-12-21)** — ADR-0155 amendment (`conv_20261221214235`): **the window rules apply where the window is known, on any provider.** `AgentOptions.WindowTokens` carries the window a cloud provider publishes; with it a cloud chat's tool schemas are fitted, its history allowance gives up what the tools take (`requestSize.held`), its output cap is lowered to the room (never refused on an estimate) and its characters-per-token ratio is learned. An unknown or roomy cloud window changes nothing. A size rejection that carries counts is answered in one step on every provider and its window adopted. When all stubs together do not fit, stubs are tightened (`tightStub`: 100 characters of description, no shape inside lists and objects), tools outside the job first. The journal's `not_local` decision is now `no_window`; the deferral line adds `tightened`. A named server or source may have one letter wrong. Eval: `TestToolRoomEval_*`.
- **1.26 (2026-12-21)** — ADR-0155 and ADR-0157 amendments: **a job run fits its tools to the window in tiers, from one measured budget.** `toolpolicy.Job.TierOf` replaces `Job.Whole`: tier 0 (the job's focus tool, `check_setup`, `read_file`, `list_directory`, the named MCP server and source, the menu-picked tool) is never stubbed; tier 1 (the drafting tools the job follows with, `capabilities`, every server's tools when none is named) is whole while the window has room and yields largest saving first; tier 2 is a stub. Consent-gated tools are stubbed too, and their stub keeps the rule sentences of their own description (`toolpolicy.ConsentNote`; a description whose rule is not found keeps the tool whole). `stubLimit` reads `TokenRatios.StubRatio(chat, model)`: the measured ratio, stored across restarts, read down to 0.125 and frozen for the chat on its first read; a model never measured is judged at 3.0. When the shrink of a history leaves the newest tool result under `newestResultReserveChars` (4,000) the turn of a local chat that may stub schemas, whose model is measured, ends with `ErrPromptTooLarge` (`blindTurn`) before it is sent. A decision still over logs at Warn with `over_chars`.
- **1.25 (2026-12-21)** — **A turn is never started without room for its answer, and a run may carry a job (ADR-0155, ADR-0157, proposed).** Local runs: the serving window is read back as `ContextBudget/4 + MaxTokens`; the prompt is estimated at the learned characters-per-token (nominal 4.0 when none is learned). Under 1,024 tokens of room the turn is refused with `ErrPromptTooLarge` and the run ends at once (never a sieve retry); under `MaxTokens` of room this request's `max_tokens` and think budget are lowered. Cloud runs are not guarded yet. `ReasoningBudgetExceeded` allows 1.25 × the learned characters per token. `Request.Job` (`script`, `panel`, `create`) is fixed for a run: `jobDeferred` sends every tool outside the job's set (`toolpolicy.Job.Whole`) as a stub, on local and cloud alike, before the measured window deferral. Every exit of the schema decision logs `tool schema fit` with a `decision` name. Slash commands `/script`, `/panel`, `/create`, `/exit` set and clear the job; a capabilities-menu pick of a drafting tool sets it too.
- **1.24 (2026-12-20)** — **A run that may stub schemas keeps one tool result of room, and an empty turn cut by `length` is an overflow, not a format failure (ADR-0155).** The room the stubs and the memory cap leave for the conversation is `conversationRoom`: the 4% share, and on a run that may stub (local assistant chat, native tools, not the 8k core list) on the smallest full-tool window (16,384 tokens, `toolpolicy.AtSmallestFullWindow`) at least `resultCapCeiling` (12,000 characters); every other run and every larger window keeps the share and an unchanged request. A turn that ends on `length` with no text and no call, on a request still over its limit, returns `errTurnOutOfRoom` to the context-size recovery instead of the XML retry. The XML retry is not sent when its request (the full tool manual) is over the limit, and an XML retry the server rejects as too large becomes the stuck signal: it never falls back non-streaming and never reaches `shrinkToReportedWindow`, which would size the native history from the XML request's counts. When the head and the tools alone are over the limit the run ends with `ErrPromptTooLarge` (`fixedPartFillsLimit`), since no sieve can make room.
- **1.23 (2026-12-20)** — **A cut-off tool call is dropped, every request is replayable, and tool schemas that do not fit a local window are sent as stubs (ADR-0155, proposed).** A turn that ends on `length` with unparseable call arguments is not run or kept: it goes to the shrink path (`cutOffToolCall`); `replayableMessages` makes every call's arguments valid JSON on the copy sent, because the model server re-parses replayed calls and answers HTTP 500. On a local assistant chat on the native path the tools outside the core are sent with the first description sentence and each property's type, enum and name when the fixed part leaves less than the conversation's share (`fitSchemasToWindow`, largest saving first, once per run); validation and the prompts read the full list.
- **1.22 (2026-12-12)** — **The usage line reads reuse and first-byte time; a cloud provider's cache count is no longer dropped.** `TokenUsage` reads the cached count under every provider's name: `cached_tokens` (llama.cpp, our own), DeepSeek's `prompt_cache_hit_tokens` and `prompt_tokens_details.cached_tokens` (OpenAI-style); none of them is 0, which still means "not said". The per-call `llm call usage` line adds `uncached_tokens`, `reused_pct`, `new_chat` (the request has no assistant or tool message yet), `ttfb_ms` (request sent to first streamed token, 0 when not streamed) and `call_ms`; a provider that reports no tokens gets an `llm call timing` line. `TurnRun.first_byte_ms` keeps the turn's first call's first-byte wait. Cloud chats will therefore start showing `cached_tokens` above 0 if the provider sends it. Tests: `models/llm_messages_test.go`, `assistant/request_size_test.go`, `assistant/usage/usagetracker_test.go`. Operator queries: `docs/guides/prompt-cache-journal-checks.md`.
- **1.21 (2026-12-11)** — **`Execute` returns the caller's history followed by what the run produced (ADR-0136).** The run keeps an append-only record next to its working history; the sieves and the shrink to a reported window (`reshape`) replace only the working copy, so the sieve's note, ledger and warning are sent to the model and never saved, a result cut for the request is saved whole, and a compaction no longer makes the chat service drop the turn (`updatedHistory shorter than llmHistory`) or save the wrong slice. Sub-section II.1 states it.
- **1.20 (2026-12-08)** — **A drawn answer is not a loop, and markup written as entities is repaired.** Both repetition guards (content and reasoning) ignore lines with no letter or digit (`dropDrawingLines`), and the content guard counts a 60-byte window only without overlap: an ASCII floor plan was cut three times as a "loop" (conv_20261208075428). `write_file` turns entity-escaped tags (`&lt;svg&gt;`, no raw `<`) in an XML file back into markup when the result parses (`tools.RepairEscapedMarkup`; only `&lt;` and `&gt;`, never a full unescape) and says so in its result; HTML and unparseable XML are refused with the fix named (`models.ToolEscapedMarkupMsg`). `append_file` and `edit_file_block` are not covered.
- **1.19 (2026-12-05, v0.171.1)** — **The sieve's stop warning follows progress and names the budget.** `ContextSieveWarning` is
  appended only when the run has a progress ledger (at least one finished tool call); before that the prune adds the note
  alone and the warning stays owed (`contextWarned` unset) for a later turn. It is matched by the owned prefix `ContextSieveWarningPrefix` (saved histories can hold older wordings) and now reads "history budget reached", not
  "context window full": the limit is the model's configured budget, which can be far below its window. Before, a chat whose
  stored history crossed a mistaken 30000 budget was told "no more tools" on its first turn and ended with no work done
  (vertex 2026-12-05). `applyPhysicalSieve`, `physicalSieve.prune`; `TestAgent_SieveNoWarningBeforeTheRunHasProgressed`.
- **1.18 (2026-11-26)** — **A chat on a small local window is shown the core tools, and the native tool reference names
  tools only.** A General chat on an 8192-token local model failed before the question was read (8724 tokens, vertex
  2026-11-21): every tool's description went both in `req.Tools` and in the system prompt's "AVAILABLE TOOLS" list.
  See §2 and §7. Open follow-ups: `docs/PLANS/README.md` → Follow-ups left by archived plans.
- **1.17 (2026-10-23)** — **A chat keeps its whole conversation.** The chat service cut the stored history to 12 KB at
  the start of every turn (`initSession`), which kept the system prompt and the first question and dropped the oldest
  messages after it, so a chat past 12 KB kept only its first question and its newest exchange: the model lost the
  conversation and a reload showed messages missing (since #31). Every path now uses the stored file's last-resort
  ceiling (256 KB), and the model's request is bounded by the sieve. `shrinkHistory` may now cut the locked head's
  messages, as a last resort after every later message is at its floor and before the newest one (a long paste in an
  earlier question, a long first answer: nothing else bounded them). The system prompt is never cut, nothing is
  dropped, and the question being worked on is not cut while it is still in the head, so a question too big alone
  still ends the run with `ErrPromptTooLarge`.
- **1.16 (2026-10-23)** — A search provider's used-up usage limit (HTTP 402, and Tavily's 432 and 433) is a terminal tool
  error, like a rejected key: the loop stops calling the tool and the operator sees "tavily usage limit reached (HTTP
  432)". A 429 stays transient. A helper is also stopped after `helperTimeout` (5 minutes, `internal/core/delegation`)
  and reported failed ("the helper ran longer than 5m0s and was stopped"); a cancelled parent still reports stopped.
  Found live: with Tavily out of quota, a research run took 736 s because the model and its helpers kept retrying.

- **1.15 (2026-10-22)** — The sub-runner port says why helpers cannot run (`SubRunner.Problem()`: unset, missing,
  not_cloud). A helper model removed from the models is `missing`, not "not a cloud model" (the lane classifier calls an
  unknown model local), so the refusal and the page name the right fix. Nothing breaks when the model is gone: the
  delegate tool is not offered, `use_helpers` is ignored and a task that still arrives is refused in words.

- **1.14 (2026-10-22)** — "Use helpers" (§15). A chat message can ask for helpers (`use_helpers`): the model's copy of
  the message gets `prompts.HelpersNote`, a context note in the form of the local-time note, so what is stored and
  shown stays as typed. A local Qwen never delegated on its own (0 of 5 replays, with or without profile guidance) and
  delegated 9 of 10 times with the note, but 0 of 10 on a trivial question or a one-line lookup, which it answered or
  searched itself.

- **1.13 (2026-10-22)** — A sieve keeps the question being worked on (§2). In a later turn of a conversation the locked
  head holds the conversation's *first* turns, and the new question sat in the middle a long tool loop makes a sieve
  drop: a research chat's second question was lost after four steps and the model went back to answering the first.
  The newest real user message (`taskIndex`: not a nag, sieve note or ledger) is now kept between the head and the
  sieve note whenever it would otherwise be dropped (`keptQuestion`), is not compressed by the physical sieve, and is
  cut last by `shrinkHistory`. A first question is already in the head and is not kept twice.
- **1.12 (2026-10-22)** — **Delegation (§15).** A run whose profile names helpers (`delegates`, SPEC-012) gets the
  `delegate_task` tool while a cloud sub-agent model is set (`agent.subagent_model`).
  - One call carries 1–3 tasks. They run at the same time as child runs through the `assistant.SubRunner` port,
    implemented by `internal/core/delegation`.
  - The parent reads back one summary per task. Each is cut to its share of the parent's result cap, never the child's
    history.
  - A child runs on the cloud model only (refused if the lane classifier says local or cannot tell), has the web tools
    only (`internet_search`, `fetch_url`), no approval handler (a blocked call fails at once, II.10), no memory and no
    delegate tool. It is unattended, in its own run ID and tracker, inside the parent's network scope.
  - Children take a separate pool, beside the run lanes (SPEC-007 §V). It is depth 1 by construction: the runner's own
    services have no runner.
  - Progress reaches the parent's stream as coarse `subagent` events, which are never checkpointed into the parent's
    session or counted as its steps. Each task's record lands in `TurnRun.Subagents`.
  - The delegate call has no per-tool timeout. The child's step limit, stuck detection and run timeout bound it, and
    the parent's run timeout bounds the call. (1.16 adds a 5-minute limit per helper.)
  - **Also:** a chat and an automation resolve their options through one function, `run.ResolveOptions`.

- **1.11 (2026-10-21)** — The recovery after a stream is cut as a reasoning loop is now provider-neutral (`reasoning.StepDown`,
  armed by `noteStuckThinking` for every workload): the next request asks for less reasoning through whichever control the provider
  uses. A local think-token model answers without thinking (as before); an effort model drops one level and never to none; an
  object model lowers its effort and stays enabled; an on/off model is left alone (switching a cloud model's reasoning off is not
  ours to do). One request, then back to normal. **Reach:** the loop guard and the stuck ceiling read only `reasoning_content`
  (llama.cpp, Qwen, NVIDIA, and OpenAI-compatible endpoints that stream it, such as DeepSeek), so the step fires for local models
  and for effort-mode endpoints that expose that field. OpenRouter's `reasoning` field (object mode) and OpenAI/Gemini's opaque
  effort reasoning are not read, so their step-down is built and tested at the resolver but dormant until the guard reads their
  text; NVIDIA's toggle has no lower level. A local run's think budget follows its output cap: when a context overflow
  reports the server's window, the budget derived from the stale cap is re-derived from the lowered one (the numeric
  `ReasoningBudget`, which the stream interceptor cuts at 3x, with it); a budget the operator configured never moves. The
  request log lines carry `reasoning=<control>` (the control the resolver actually set; the legacy `reasoning_budget` they
  printed was always 0 for a think-token request), and `fetch_url` logs its own cut as `tool result cut | tool fetch_url`.
  `fetch_url` also sizes a non-HTML page by encoded length (`fitHeadTail`): `proxy.TruncateResult` counts raw characters and
  always adds its marker, so such a result was over the cap before escaping and was cut a second time by the agent.
  The default temperature is unset for every provider (see §Temperature).

- **1.10 (2026-10-21)** — Two guards for a run that ends on a line of prose after its model looped. (1) A text-only turn that
  ends by announcing an action it did not take ("I found several items. Let me fetch the pricing page to confirm.") is not a
  final report once the run has used a tool: it is kept in the history and the model is nudged (`UnfulfilledIntentNudge`:
  call the tool, or write the final report), at most `unfulfilledIntentMax` (2) times per stretch of progress, after which the
  text is accepted as before (`endsWithUnfulfilledIntent`, `handleTextTurn`). (2) A stream the repetition guard cuts as a
  reasoning loop, in a run that has already used tools, goes to the nag recovery with the native tools offered, once per stretch
  of progress (`loopCutNagMax`), instead of the XML-mode retry that drops the tools; a second cut in a row, an empty stream and a
  loop on the first turn keep the retry chain.

- **1.9 (2026-10-21)** — The cap on one tool result is sized per tool turn from the room left in the request, no longer a fixed
  3000 characters. Found on a 16k local model (plan `PLANS/agent-loop/large-result-storage.md`, Phase A): every `internet_search`
  result (5.5 to 7.4 KB, 42 of 42 in recent sessions) was cut to under half, and a 7 KB file took three reads that the model
  sometimes stopped after two (4 of 8 complete; with the whole file in front of it, 8 of 8). `resultCapFor(size, calls)`
  (`assistant/result_cap.go`): `clamp(3000, 12000, 0.5 × (requestLimit − request size) ÷ calls in the turn)`, computed once before
  the turn's tools run and used by the tool (through `models.WithResultCap`) and by `appendToolResult`. The 3000 floor is today's
  behaviour, a model with no budget keeps it, and each result takes half of what is left, so the caps shrink as the request
  fills and cannot push a run past its window. Switch: `agent.adaptive_result_cap` (default on; Settings, Runs; chat and
  automations; applies to the next run). Long runs reach the sieve's limit one or two results earlier than a fixed 3000.
- **1.8 (2026-10-18)** — The sieve no longer splits a tool call from its result, and the loop records the prompt cache. Found
  in a 141 s run on vertex (plan `PLANS/agent-loop/run-efficiency-and-convergence.md`): the sieve kept
  `[system, task, assistant(tool_call)]` as its locked head and dropped that call's result, so request 8 carried an orphaned
  call and the saved conversation kept it for every later turn. (1) `keptHead` stops the locked head before the tool loop and
  `tailStart` grows the tail back to the call that made its first result, in the physical, reactive and aggressive sieves; the
  tail may grow by one batch of results, and `shrinkHistory` still runs after the prune, so the request still fits. (2)
  `proxy.RepairToolPairing` runs once when a run takes its working copy of the history (`newRunSession`), native tools only,
  and drops a call without a result and a result without an earlier call, so a conversation saved by an older build heals. A
  guardrail approval does not start a new run (the backend waits in place on the decision channel), so no live call is
  dropped. (3) `TokenUsage.CachedTokens` (llama.cpp `timings.cache_n`, also when the server sends `usage`; an earlier chunk's
  count survives a later usage-only chunk) is summed per run into `TurnRun.CachedTokens` and logged per call
  (`llm call usage`): cached near prompt when the cache works, near zero after a history rewrite. **When the sieve fires, the
  note, the ledger and the one-time wrap-up warning are exactly as in 1.7**: a replay of the measured run's request 8 warns at
  every history budget from 14 to 22 k chars, with no broken pair. Result-body stubbing was built and reverted in the same
  change: it avoided the warning that ended that run, and nothing yet replaces it.
  (4) **A chat run a repetition detector stops now answers instead of failing** (`stopOnLoop`, `session.go`): when the duplicate,
  spiral, alternating, cycle or same-target detector fires on the assistant channel and the run has a tool result, one tools-off
  turn (`finalizeReport` with `prompts.LoopStopFinalizePrompt`, a `SYSTEM:` control message: answer from what was found, say what
  is missing, do not invent it) replaces the error. Only an answer the model wrote counts; a synthesized statistics summary, a
  model that keeps calling tools with tools off, an automation (a loop is a failure it must report) and a run with no tool work
  keep the `LoopError`. It only ever replaces a failure. Found in a 2026-10-18 local run: a 503 made the model repeat one URL,
  the detector stopped it, and the user got an error and an empty answer.
  (5) **Progress monitor** (`progress` package, wired in `appendToolResult` via `Agent.progressNote`; chat runs only). The
  repetition detectors key on a call's tool and arguments, so a model that rewords its query each call is invisible to them
  while the results repeat. The monitor judges the results: the share of a read-only result's content (word 4-grams of its
  string and number values, so JSON field names never count) that the run has not seen. A result is *stale* below 20 % new,
  or below 50 % new when its call's arguments overlap an earlier call of the same tool by at least 60 % of their words (a
  reworded query). Streaks are counted per tool, so a page fetched between two searches does not reset the searches'
  streak, and any non-read-only call (`toolpolicy.EffectReadOnly` is the test) resets every streak. At 2 stale results of one
  tool the result carries one factual line, `[progress note: the last 2 <tool> results added nothing new to what you already
  have (N useful results so far).]`; at `StrongAfter` (a sixth of `MaxSteps`, clamped 4..6) one more, adding `Answer from what
  you have, and say what is missing.` Each level is raised once per streak and re-armed by progress. The line is appended to
  the newest tool result, so the cached prefix is untouched, and it never replaces the sieve's wrap-up warning, which is
  unchanged. Automations are not watched. Measured limit: replayed over the 2026-10-18 141 s run it stays silent, because
  that run's searches were genuinely partly new (38 % and 64 %); the monitor catches repeats, not a search engine that never
  holds the answer.
- **1.7 (2026-10-18)** — The context budget measures the request the server will count, and an overflow is answered in one
  step. Found on vertex 2026-10-17: a 16,401-token prompt in a 16,384-token window on Qwen3.6, rejected twice, the run then
  idling to its deadline. `measureRequest` (`request_size.go`) sizes the prepared messages plus, for a local native-tools
  request, the tool schemas (they ride in the `tools` field and the server renders them into the prompt; about 6 KB, 1.8k
  tokens, for the twelve built-in tools). On a **local** model `ContextBudget` is derived from the window (window minus the
  output reserve, stated at 4 chars a token), so the limit is scaled by the model's measured chars per token
  (`orchestrator.TokenRatios`, learned from the server's own prompt counts, default 3.0 before the first): dense tool output
  costs 2.7 to 3.4 chars a token (JSON search results, raw HTML) against 4.1 for prose. On a **cloud** model `ContextBudget`
  is a history allowance chosen for cost, not a window, and is used as given, measured by messages alone. The physical sieve
  prunes to the limit less the request's overhead and then `shrinkHistory` cuts oldest first to a floor (after the locked head
  oldest first, then the head's own messages, then the newest message, then the question being worked on unless it is
  still in the head; the system prompt, the sieve's own messages and tool-call arguments are never cut). A rejection of a local model's
  request is a typed `providers.ContextOverflowError` (llama.cpp's `n_prompt_tokens`/`n_ctx`, or the counts in OpenAI,
  Anthropic and Gemini prose); the recovery cuts to that window in one step, teaches the ratio, and ends the run with
  `models.ErrPromptTooLarge` when the part that cannot be cut already fills the window. A context-size rejection of the
  stream no longer falls back to re-sending the same prompt non-streaming. llama.cpp's final stream chunk carries
  `timings` (prompt plus cached tokens) rather than `usage`; `ChatResponse.ReportedUsage` reads either, so local runs now
  record prompt tokens too. Plan: `docs/PLANS/ARCHIVE/agent-loop/request-size-estimator.md`.

- **1.6 (2026-10-17)** — The loop follows the run's prompt profile (SPEC-012). An **answer-first** profile treats a plain
  text first turn as a complete answer: `checkTaskCompletion` no longer needs a prior tool result, `enforceRelaxedCap` (the
  no-tool output cap, which cut a long knowledge answer mid-sentence) does not apply, and the empty-turn and reasoning-stuck
  nudges invite an answer instead of demanding a tool call (`AnswerFirst*Nag`; the escalated one keeps the opening words the
  chat view hides). The profile's tool set narrows the schema with `ExcludedTools`, and its `max_steps` replaces the model's.
  An agent with no profile behaves as before (`profile.Unprofiled`). A chat's system message is rebuilt every turn and holds
  no clock. A final turn that is only unreadable tool-call text ends with a plain explanation (`MsgUnreadableToolCall`)
  instead of the raw JSON, and a run stopped for repeating itself reports that in words (`repetition.LoopError`). The native
  tool probe waits out a model that answers 503 "Loading model" (`ProbeLoadingWait`), the prefill is not doubled when a model
  restates the call, and a complete call missing its closing `</tool_call>` is accepted.

- **1.5 (2026-10-09)** — A rejected credential carries a short reason for people (`models.ToolUnavailableError`,
  `models.UnavailableReason`); warnings use it instead of the provider's raw response, which stays in the tool result
  for the model. Earlier in 1.5: An essential tool that becomes unavailable in a **chat** turn is also recorded as a warning
  (`<tool> unavailable: <reason> — check its configuration in Settings`, reason clipped) and saved on the turn's run
  record (`TurnRun.Warnings`), which the chat shows under the answer. Measured on vertex: the model routed around a
  rejected search key and never told the user, so the warning no longer depends on the model.

- **1.4 (2026-10-08)** — Tool-call batch semantics (§II.6). The calls of one assistant turn are all emitted
  before any result, so none depends on another's output. A non-fatal failure of a read-only tool
  (`toolpolicy.EffectFor`) no longer stops the batch; every early stop answers the calls it left unrun with
  `prompts.ToolCallNotExecuted`, so each tool_call id has a result (a 2026-10-07 run resent an unanswered
  `fetch_url` id on every later request). Failures within one batch count once toward the consecutive-failure
  bound. The content-with-tools fallback (§II.5) now actually fires: `hasOnlyHousekeepingTools` matched no
  tool before, and a later substantive tool turn clears the saved text.
- **1.3 (2026-10-05)** — Reasoning stuck detection no longer uses the reasoning budget as a proxy for
  "this model does not think" (it compared characters with a token count and aborted legitimate thinking
  at about 2K tokens, wasting ~80 s per abort plus a retry). New content-based reasoning-loop guard; the
  per-stream duration cap counts from the first token and is 5 min. `resolveReasoningSpec` keys on the
  workload class (SPEC-005 §4), so a local workload behind an OpenAI-style slug gets think tokens.
  A think-token budget is sent with `reasoning_budget_message` (a wrap-up text llama.cpp appends to the
  reasoning at the budget): without it the model carries on working in the visible reply (measured on
  Qwen3.6: 4.4K characters of notes before the answer). After a local stream is aborted as stuck, the next
  request turns thinking off once (`chat_template_kwargs.enable_thinking=false`), so the retry cannot loop in
  thinking again; cloud providers are never switched off.
- **1.2 (2026-10-01)** — Turn run records and provider-reported tokens. Each chat turn's user
  message carries `run` (`models.TurnRun`: model, start, duration, and the provider's own prompt /
  completion token counts when it reports them). Streams read an optional `usage` (llama.cpp's
  final chunk, an OpenAI-style usage-only chunk) without asking for it. The tool-support fallback
  now sends `SanitizeHistory`'d messages: it used to resend raw history, leaking persisted `error`
  and `reasoning_content` to the provider.

- **1.1 (2026-09-29)** — Reference corrections (no behavior change): the guardrail decision store
  lives in `assistant/agent.go` (there is no `guardrail_decision.go`); the streaming markup filter
  `FilterStreamingMarkup` lives in `assistant/stream.go` (tested in `stream_test.go`, not
  `content_filter_test.go`); `executePlan` is the plan-execute loop strategy's shared primitive, not
  an `execute_plan` tool (SPEC-010); the reasoning capability table is
  `providerReasoningCapabilities` in `assistant/reasoning/reasoning_param.go`.

## I. Intent
The agent loop (`assistant/agent.go`) executes multi-turn tool-augmented conversations. It orchestrates model inference, tool call parsing, tool execution, and history management. It must be model-agnostic — supporting both local models (via text-based XML tool calls) and cloud models (via native tool schemas) — and resilient to model-specific failures.

> **Loop strategies:** the agent loop archetype is selected per-model via a pluggable
> loop-strategy engine (react, plan-and-execute, evaluator-optimizer) defined in
> **SPEC-010** (`docs/SPECS/agent-loop-strategies.md`). All strategies compose the shared
> turn primitives specified here; selection is deterministic (config), never LLM-chosen.

## II. Functional Requirements

### 1. Main Execute Loop
- Accept a conversation `history` and iterate up to `maxSteps` turns (default 25, overridable per-model).
- Each turn: list tools, check context budget, call the LLM, parse tool calls, validate against registry, execute, append results.
- Global timeout: 30 minutes. Per-turn timeout: 10 minutes.
- **Returned history.** `Execute` returns the caller's `history` unchanged, then the messages the run produced, in order (ADR-0136). A caller saves `updated[len(history):]`. The working copy the sieves compact is never returned.

### 2. Context Budget & Physical Sieve (Constitution II.6)
- Default budget: 8,000 characters (overridable via `ModelConfig.ContextBudget`).
- When exceeded, first attempt **compression**: truncate long Content (>4000 chars) and ReasoningContent (>2000 chars) in older messages to head+tail with `...[Truncated]...` marker.
- If compression is not enough: keep the Locked Head, insert sieve marker, keep the last 10 messages (Priority Tail). The head is the system prompt, the task and any context *before the first tool step* (at most 3 messages), and the tail starts at the call that made its first result: **a sieve never keeps a call without its result or a result without its call** (`keptHead`, `tailStart`; test `TestSieves_NeverSplitACallFromItsResult`). **The question being worked on is kept too**: in a later turn of a conversation it lies after the head, so the sieve keeps that one message between the head and the note when it would be dropped (`taskIndex`, `keptQuestion`; tests `TestSieves_KeepTheCurrentQuestion`, `TestPhysicalSieve_DoesNotCompressTheCurrentQuestion`).
- **Progress ledger**: every sieve inserts, immediately after the byte-exact sieve note, ONE ledger message
  (`prompts.SieveLedgerHeader` + lines like `✓ write_file smoke/hello.txt`, `✓ execute_terminal_command "uname -a" → Darwin …`,
  `✗ execute_terminal_command "npx tsc" → exit status 1`). Recorded in `appendToolResult` (the single choke point for every
  tool result, including guardrail denials, which are ✗); a result is a failure only when it is a JSON object with a non-empty
  `error` field. Consecutive identical lines collapse to `×N`; capped at 5% of `ContextBudget` (300–2000 chars, 1200 if
  unresolved), newest kept with a `(+N earlier steps omitted)` line. A new prune removes the old ledger first. No LLM call;
  ~10 µs per record+render (`BenchmarkRunLedger_RecordAndRender`). File contents/arguments never enter the ledger.
- **Sieve messages are replaced, not stacked** (`withoutSieveMessages`): each prune first removes the previous
  sieve note, progress ledger and context warning. On a small window the physical sieve fires on every turn after
  the first prune (the 10-message tail alone can exceed the budget); before this, up to four copies of the warning
  accumulated in one request.
- **A small local window gets the core tools** (1.18): a run on the assistant channel with no allow list, whose local
  context budget is below what a 16384-token window derives (`toolpolicy.IsSmallWindow`), is shown only the filesystem,
  search, network, memory, system, security and automation categories (`toolpolicy.SmallWindowTools`, applied in
  `Agent.fitToolsToWindow` when the run is built, never mid-run). Automations, runs with an allow list (helpers) and
  cloud runs are never trimmed. The admin model view carries `small_window` from the same rule.
  `TestFirstChatRequest_FitsAnEightKWindow` pins a General chat's first request under an 8k window's limit.
- **Tool schemas that do not fit a known window are sent as stubs** (ADR-0155, proposed): on an assistant chat with native tools, on a local model or a
  cloud model whose window its provider publishes, not on the
  small-window core list, whose head system message, memory floor and full tool schemas leave less than the conversation's room
  (`conversationRoom`: the 4% share `hotMemoryConversationShare`, raised on the 16,384-token window to one tool result at its ceiling,
  `resultCapCeiling`; the memory cap leaves the same room) of the request limit, every tool outside the core (`toolpolicy.KeptOnSmallWindow`) is sent with its first
  description sentence and its property names with their types only (`Agent.fitSchemasToWindow`, `tool_defer.go`), decided once per run so the
  request stays byte-identical every turn. All tools stay on the wire and callable. Only the wire list is stubbed (`wireTools`, used by
  `prepareTurnRequest` and `measureRequest`); validation, the tool manual and the plan prompt read the full list. When every stub together does not
  fit, stubs are tightened (`tightStub`). Below the trigger, on a cloud model whose window is not known, an automation or the XML path nothing changes.
- **An empty turn cut by `length` on an over-limit request is an overflow** (1.24): `handleEmptyStream` returns `errTurnOutOfRoom` (a
  context-size error without server counts, so the sieves run) instead of retrying in XML mode. The XML retry is skipped (stuck signal for the nag
  recovery) when its request is over the limit (`xmlRetryFits`), and a size rejection of the XML retry becomes the stuck signal too
  (`xmlRetryOverflow`): never a non-streaming resend, never the shrinker. When the head system message and the tools alone are over the limit,
  the recovery ends the run with `ErrPromptTooLarge` (`fixedPartFillsLimit`). An empty turn within the limit, one that ended for any other
  reason, and every cloud run keep the retry chain.
- **The budget covers the request, scaled for the model** (2026-10-18): see 1.7 above. Sizing lives in `request_size.go`
  (`measureRequest`, `requestLimit`, `shrinkHistory`, `shrinkToReportedWindow`); `sieve.go` keeps the message-dropping
  sieves and calls `shrinkHistory` last.
- **One-time wrap-up warning**: `ContextSieveWarning` ("deliver your final answer NOW …") is appended by the first
  physical prune of a run that has made progress (non-empty ledger, 1.19) only (`runSession.sieve.contextWarned`, decision 2026-10-01); later prunes add the note and
  ledger but no warning, so a run that keeps working is not told to stop each turn. The reactive and aggressive
  sieves (context-overflow recovery) never added it.
- **Critical**: `recentCalls` (repetition detector) MUST survive the sieve boundary.
- **Reactive Sieve**: When the LLM returns a context-size overflow error (e.g. `request exceeds the available context size`), the agent applies an aggressive sieve (keep only system + task + last 3 turns) and retries.  This catches cases where the character-budget sieve didn't fire because the model's actual token context is smaller than expected (e.g. llama.cpp with `--ctx-size 8192` but `n_ctx_train` reporting 262K).

### 3. Tool Call Extraction (Constitution II.4)
- XML-only: `<tool_call>{"tool":"...","args":{...}}</tool_call>`.
- Parsed by `proxy.ParseContentToolCalls()`.
- Failed parses return a structured `ParseError` with `XMLFound`, `JSONError`, and `ToolName` fields.
- Valid tool calls are validated against the provider's tool list via `proxy.ValidateToolCall()`.

### 4. Repetition & Loop Detection
- Track up to 3 recent `(name, args)` pairs.
- Consecutive identical calls increment `duplicateStreak`.
- At 3 duplicates: hard error ("infinite loop detected").
- `system_error` tools are exempt.
- Single-tool spiral: 12+ consecutive calls to the same tool that recycle ≤4 distinct argument values (no exploration) → hard error ("spiral detected"). A burst of varied-argument calls to one tool (e.g. an audit automation running a sequence of distinct shell commands) is legitimate batching (Constitution II.1), not a spiral; identical-argument repeats are caught earlier by the duplicate detector.
- Sequence-repeat (n-gram): tool-call cycles of length 3–5 repeating ≥3 times in the last 30 calls → hard error ("repeating N-tool cycle detected"). Cycle keys are `(name, args)` pairs, so runs that legitimately use one tool with varying arguments never form a false cycle; single-tool stagnation with varied args remains bounded by the consecutive spiral detector.
- Alternating oscillation: ≤30% unique (tool, args) calls over the last 20 calls for 15+ turns → hard error ("alternating tool spiral detected"). Keys are full (tool, args) pairs, so a run that dominates on one tool with varying arguments (exploration) never trips it — only genuine recycling of the same calls drives the unique ratio down.
- Same-target oscillation: one path hit by 6+ distinct tools in a single turn → hard error ("same-target oscillation detected").

### 5. Exit Heuristics

**Natural completion (automation + chat tool loops):**
- Content-only assistant message (≥20 chars after stripping inline reasoning blocks such as `<think>`/`<reasoning>` tags, no tool calls) with at least one tool result anywhere in the run's history → complete.
- Reasoning-only interleaves (empty content, large `ReasoningContent`) between tool results and the final answer do not block completion; the completion gate searches the entire history for a tool result, not just the immediately-preceding message.
- Premature termination guard: empty output or 3 consecutive identical assistant messages without tool calls.
- Content-with-tools fallback: when the model writes visible text AND calls tools in the same turn, and every call is housekeeping (`toolpolicy.EffectHousekeeping`: `memory_update`, `automation_journal`), the text is saved. If the next turn is empty, the saved text is used as the final answer; a natural-completion turn at least 2x shorter is a sign-off and the saved text is kept (`keepReportOverSignOff`). A later turn with any other tool clears the saved text; a later housekeeping turn replaces it only when its text is not at least 2x shorter (`noteContentWithTools`).
- **Output-cap truncation guard** (`finish_reason="length"`): the stream layer surfaces the upstream `finish_reason` on the turn message (choice-level JSON, `models.Message.FinishReason`; never serialized into replayed history because strict providers reject unknown message keys). A content-only turn whose generation hit the output-token cap (`finish_reason == "length"`) is a **truncated final answer, not a complete one** — `checkTaskCompletion` must not finalize a cut-off report. Both `handleTextTurn` (natural completion) and `finalizeReport` (deterministic finalization turn) instead keep the partial, inject the bounded continuation nudge `LengthContinuationPrompt` ("Continue exactly where you left off. Do not restart or repeat prior text. Finish the answer directly." — mirrors Hermes's `_LENGTH_CONTINUATION_OUTPUT_LIMIT`), and run the next turn with the partial in history. Fragments accumulate in `truncatedParts` and are stitched at completion by `joinTruncatedParts` (newline glue where two fragments would join without whitespace, port of Hermes `_join_truncated_parts`), bounded per run by `lengthContinuationMax` (2). A clean `finish_reason="stop"` is untouched — this guard only fires on genuine output-cap truncation, never on a model choosing to stop. See `docs/audits/2026-08-30-llm-smoke-test-incomplete-run.md` (Resolution section).
- **Unfulfilled-intent guard** (`endsWithUnfulfilledIntent`, `intent.go`): the last sentence of the last prose line announces an action ("Let me fetch…", "I'll search…", "Next, I need to verify…" — a closed verb list, so "Let me know" and "I'll need your decision" do not match; a table row or code fence is not prose). It is a hint that triggers one bounded nudge, never a verdict that discards the text; it applies only after the run has used a tool, and the count re-arms with each successful tool turn. Measured on the 11 final reports in a real run history: one match, the incident's one-line "report".
- **Truncated ReAct scaffold guard** (`endsWithBareActionMarker`): a turn whose **last non-empty line is a bare `Action:` marker** — the delimiter the system prompt's own `Thought -> Action` contract places on its own line before every tool call — is a truncated tool-call attempt, never a final report. Matching the full line (not a word suffix) means a report that merely ends with "...the action:" is still a valid completion. Enforced uniformly at every completion surface so all loop strategies behave identically: `checkTaskCompletion` + the parse-error trust branch (react / evaluator-optimizer), `finalizeReport` (plan-execute + the react recovery ladder), and `bestAvailableAnswer` (fallback answers must never surface a scaffold). It is rejected by `checkTaskCompletion` **and** by the parse-error trust branch (`handleParseErrorFeedback`), which previously re-accepted any non-empty XMLFound=false content as a completion — the back door that let the llm-smoke-test run finalize as "completed" after the model stopped mid-`Action:`. The turn then flows into the recovery ladder (format feedback / nag) so the run continues. See `docs/audits/2026-08-30-llm-smoke-test-incomplete-run.md`.

**Chat mode (additional):**
- Step 1: single-turn response with no tool calls → exit.
- 2 consecutive assistant messages with no tool calls → exit.
- Assistant reply with substantive content and no tool calls, at least one tool result in history → exit.
- Premature termination → exit.

### 6. Error Recovery
- Parse errors: inject `ParseError.Feedback(availableTools)` — specific format guidance with valid tool names.
- Empty response after tool calls: inject ONE `AutomationNagPrompt` (one-shot nag). If the next turn is still empty, use the saved content-with-tools fallback or best-available assistant text — the agent does not nag perpetually.
- Plain text without tool calls in native-tools mode: accepted as completion (Hermes-aligned). No nag, no rejection — text without tools IS the completion signal.
- Tool validation failure: treat as parse error, clear invalid tool calls, inject feedback.
- Content too long (write exceeds server JSON parse limit): inject `AutomationContentTooLongPrompt` — instructs the model to use `write_file` for the first chunk, then `append_file` for subsequent chunks.
- Write file content size is NOT enforced by the Go handler. The manifest `maxLength` was removed entirely — server-side grammar constraints were causing silent truncation at exactly `maxLength` chars. The model's own `max_tokens` is the only output cap. If content exceeds server JSON parse limits, the natural JSON parse error triggers recovery.
- **Tool error classification** (`docs/PLANS/ARCHIVE/cross-cutting/tool-error-classification.md`). Errors are classified by *who can fix them*: **terminal** (operator-actionable — missing/rejected credential, used-up usage limit, disabled integration) is marked by the tool wrapping `models.ErrToolUnavailable` with `%w`; **transient** (timeout/429/5xx) and **input/content** (404, bad URL, blocked filename) stay plain and are model-actionable; **security-boundary** denials keep their existing synchronous, non-approvable path. Only a *marked* error changes loop behaviour:
  - the failing tool is **disabled for the remainder of the run** (the run's `toolFailureState`) — a re-call is short-circuited with a directive tool-result instead of executing (no network);
  - the tool result is an actionable directive (`prompts.ToolUnavailablePrompt`), never the raw provider error;
  - **delivery/side-effect tools** (`toolpolicy.FailurePolicyFor(tool) == WarnOnTerminalError`, currently `notify_user`) are non-fatal in **every** channel: the failure is recorded as a warning (`Agent.ToolWarnings()` → run-meta/ledger `warnings`) and the run continues, because the work product still exists offline;
  - **essential tools** fail an **automation** run (no user present to fix configuration) and let a **chat** run continue so the model reports the failure; in chat the failure is also recorded as a warning (the short reason of a `models.ToolUnavailableError`, e.g. "brave rejected the API key (HTTP 422)", else the error text clipped to 300 chars) and saved on the turn's run record (`TurnRun.Warnings`, shown under the answer), so the operator learns of it whatever the model writes — automations get no duplicate warning, the run error is their record;
  - an unclassified error is unchanged record-and-continue (fail-open).
- **Arguments are repaired before a call (ADR-0173).** `validateToolArgs` (react loop and plan steps) repairs each call against the tool's full schema with `stacksdk.RepairArgs`, only where the schema leaves one reading, before the guardrails read it; an argument whose name says path, command, address or tool is not wrapped, unwrapped or respelled. What is still missing or empty is refused, all of it in one answer.
- **Consecutive tool-failure bound.** In a chat, a tool that errors `toolFailureStreakLimit` (3) times with no successful call of any tool between is stopped (`prompts.ToolStoppedPrompt`) and the other tools stay usable; `runFailureStreakLimit` (6) consecutive errored calls of any tools, calls of a stopped tool included, suppress all further tool calls (`prompts.ToolCallsSuppressedPrompt`) so the model finalizes instead of flailing (ADR-0170). An automation run fails at 3 of any tools. Every streak resets on any successful tool call. Within one batch (one assistant turn's calls) only the first failure since the batch began or since its last success counts, so three failing reads in one turn are one increment; plan steps and lone calls count one by one. A refusal that carries the answer the call was checked against (`stacksdk.ToolResult.Corrective`, `models.ErrCorrectiveRefusal`; ADR-0158) neither counts nor resets: it counts against its own tool (`revisionsPerTool`, 3), and the third ends that tool alone (`prompts.ToolRevisionsSpentPrompt`).
- **Tool-call batch continuation.** All calls of one assistant turn are emitted before any result, so a call can depend only on another's side effects. Each tool has a side-effect class (`toolpolicy.EffectFor`: read-only, housekeeping, or mutating — the default for unlisted and MCP tools). A non-fatal execution failure of a read-only tool lets the batch continue; one of an outside tool marked read-only (`proxy.Tool.ReadOnly`) lets only its reads continue and skips the rest (ADR-0171); a failure of any other tool, invalid arguments, a guardrail denial, or a run-fatal error stops it. On every early stop the calls left unrun get the tool result `prompts.ToolCallNotExecuted`, so every tool_call id is answered on both the native and the XML/text path (strict OpenAI-style APIs reject an unanswered id). These results bypass `appendToolResult`: they do not reset the guardrail denial streak, enter the progress ledger, or count as tool calls. A salvaged truncated write still ends the run without them (the turn's tool calls are dropped).

### 7. Native Tool Support (Constitution II.5)
- Controlled by `Agent.useNativeTools` (resolved from `AgentOptions.UseNativeTools` > `ToolProvider.UseNativeTools()`).
- When true: native tool schemas passed in `req.Tools`, LLM server sends tool-call deltas natively. The system prompt's
  "AVAILABLE TOOLS" reference names the tools and keeps its rules; it does not repeat their descriptions (1.18).
- When false: tools stripped, tool manual injected into system prompt as text.
- The HTTP client (`client.go`) does NOT strip tools — the agent controls this.
- **Effective format resolution** (`LLMRuntimeManager.EffectiveToolCallFormat`): explicit `tool_call_format` ("native"/"xml") wins. Cloud workloads default to "native" (`ApplyMetadataDefaults`). A **local** OpenAI-compatible model with an unset format is probed once against its serving endpoint (`OpenAICompatibleProvider.ProbeNativeTools` — a minimal chat request with a tiny `tools` schema; `finish_reason == "tool_calls"` ⇒ supported) and the result is persisted onto the stored model config. Probe failures are not cached (XML fallback for that turn, re-probed next resolution). This removes the per-model `tool_call_format` patching that weak XML-format local models required — llama.cpp `--jinja`, Ollama, LM Studio, vLLM and friends are detected automatically, while XML-only servers keep XML text mode. **Ordering invariant**: the format must be resolved **before** the agent is built — `executor.go` calls `EffectiveToolCallFormat` ahead of `buildAgentOptions`/`NewAgent` (and the chat path resolves in `resolveModelConfig` before the agent builder). `ApplyModelConfig` locks `UseNativeTools` from the stored config at build time; resolving after `NewAgent` would leave the first cold-cache run (post-restart) in XML text mode with no `tools` array (2026-08-31 14:26 regression).

### 8. Reasoning Stuck Detection & Fallback
- Length ceiling: `stuckThreshold()` returns `max(maxTokens * 2, MinReasoningStuckThreshold)` characters (`max_tokens / 2` tokens at 4 chars per token). Safety net for servers not enforcing reasoning budgets; loops are caught sooner by content (next bullets).
- No budget-based early cut: a stream is held to the same ceiling whatever its provider reports as a reasoning budget. A model reached through an OpenAI-style URL has no budget to read (budget 0) yet its thinking is legitimate, and the old `reasoningBudget == 0` cut fired at `maxTokens` **characters** (a token count compared with characters, about 2K tokens of thinking), aborting real work.
- Detection: stream produces only reasoning content (no text, no tool call deltas) exceeding the derived threshold.
- Empty tool_call spiral: ≥`emptyToolCallSpiralLimit` (3) closed empty `<tool_call></tool_call>` blocks in pure reasoning also triggers stuck (before char threshold). Dangling open tags not counted. Same recovery path as char-threshold stuck — does not fail the run. Lifecycle payload includes `empty_tool_calls` count. See `countEmptyClosedToolCalls()`.
- Embedded tool call recovery: before declaring stuck, scan reasoning content for `<tool_call>` blocks. If found, extract the tool calls directly into `fullMsg.ToolCalls` — reasoning text stays in `ReasoningContent` and is never promoted to `Content`. The llama.cpp server already separates `reasoning_content` from `content` at the wire level; this function bridges the gap when the model writes tool calls as text inside reasoning instead of using native deltas. See `tryExtractToolCallFromReasoning()`.
- Content-level repetition guard: when the streamed visible `Content` is dominated by verbatim repeated fragments (a single 60+ char window, counted without overlap, or a repeated line covering ≥50% of the text, minimum fragment 400 chars, fail-open; lines with no letter or digit — drawn rules, grids, empty box rows — are ignored, `dropDrawingLines`, so an ASCII diagram in an answer is not a loop) **and** no native tool calls have been parsed, the stream is aborted and routed into the same `[stuck]` recovery as char-threshold stuck. This catches degenerate loops that write visible content (e.g. a model echoing a malformed tool-call dialect as ~190 closing tags) with no tool calls and no progress — a shape the reasoning-only stuck detector and the tool-call repetition detector both miss. See `isRepetitionDominated()` (Hermes Agent `repetition_guard` port). Real tool calls are never discarded: the guard requires zero parsed calls.
- Reasoning-loop guard (`reasoning_repetition.go`): while a stream is still only thinking, once per 1 KB of new reasoning the last 4 KB (whitespace collapsed, otherwise as written) are compared with themselves: (lines with no letter or digit are dropped first, `dropDrawingLines`, so a drafted drawing is not a loop) if at least half of the 64-byte windows already occurred earlier in that tail, the stream is aborted into the same `[stuck]` recovery (`lifecycle` `stuck_detected` with `reason: reasoning_repetition`). It judges what is written, not how much, so a loop stops in about 3K characters (25–35 s) instead of running to the ceiling. Measured on 24 real reasoning segments (up to 8K characters) the highest score was 0.06 against the 0.5 threshold; one sentence and paragraph cycles were flagged within 4K, while a drafted CSV, an HTML table and a per-file checklist (rows differing only in numbers or ids) are not (digits are deliberately not normalised). Stays on when `SkipStuckCheck` is set (a loop is a loop on every path). Residual: paraphrased loops, loops that only count up and loops with a period over about 2K characters are only caught by the ceiling or the duration cap.
- Per-stream duration cap: a stream producing no native tool calls and no natural completion beyond `streamMaxDuration` (default 5 min, test-shortenable) is terminated. The clock starts at the **first token**, not the request: a busy local server can spend a minute on prompt processing before it generates anything. The wait for the first token of a **cloud** stream has its own bound (`streamFirstTokenTimeout`, 3 min); local workloads are exempt (prefill of a large prompt can legitimately be slow). Unlike the repetition guard, the accumulated content is preserved (it may be a genuine slow report) — mirroring char-cap termination so the partial turn is evaluated or salvaged.
- On stuck: stream is aborted, `lifecycle` event (`stuck_detected`) emitted with `reasoning_chars` (and `empty_tool_calls` when spiral).
- **Token budget enforcement at the stream layer**: when the orchestrator's `StreamInterceptor` signals `ShouldTerminate` (token or reasoning budget exceeded), `processStream` returns nil, ending the stream client-side. Upstream servers do not always enforce `max_tokens`; without this client-side termination the model can generate indefinitely. A char cap of `maxTokens * 7` (4 before SPEC-005 1.13, which counts content at its real size and cuts at `max_tokens` x 1.2) (via `exceedsContentCharCap`) is a fallback safety net for the case where the token counter underestimates output. The agent loop evaluates the partial turn (e.g. `isPrematureTermination`, `handleEmptyStream`, or normal turn processing) so the response is not silently dropped.
- Fallback chain (after a stuck stream):
  a. **Native tools + empty stream** → depends on `usePrefill`:
     i. **Native-only** (`usePrefill=false`): `[stuck]` placeholder injected as assistant message. On the next turn, `handleNoToolCalls` fires the one-shot nag — the model gets one recovery attempt with `AutomationNagPrompt`. If still empty, the saved content-with-tools fallback or best-available answer is used. No perpetual nagging.
     ii. **XML-text** (`usePrefill=true`, e.g. local models): retry via XML streaming — temporarily disable `useNativeTools`, suppress `tool_choice`, suppress `reasoningBudget`, skip stuck check (user sees tokens in real-time), emit `lifecycle` event (`fallback_started`).
  b. **XML stream also empty** → fall back to `computeNextResponseNonStreaming` as last resort.
  c. **Non-streaming also fails** → starvation count increments. After `DefaultStarvationLimit` consecutive no-tool-call turns, the run fails with a stall error.

### 9. Lifecycle Events for UI Progress
- `lifecycle` event type with `phase` field:
  - `agent_thinking`: emitted at the start of every LLM call (pre-response compute wait) — frontend flips to a neutral "thinking…" status. Carries no content/reasoning fields; never fabricated model output.
  - `stuck_detected`: model stuck in reasoning loop, `reasoning_chars` included.
  - `fallback_started`: fallback mode engaged, `reason` and `mode` included.
  - `fallback_waiting`: non-streaming fallback in progress, `elapsed` time included (15s heartbeat).
  - `fallback_completed`: fallback succeeded.
  - `guardrail_violation`: synchronous guardrail rejection (path/workspace boundary, no approval flow) — payload `{tool, error}`. Surfaced as its own chat segment.
- Lifecycle events are appended as system messages in the frontend (never overwrite assistant streaming content).
- The heartbeat in `computeNextResponseNonStreaming` now uses `lifecycle` (`fallback_waiting`) with elapsed time instead of `tool_stream`.

### 10. Goroutine Lifecycle in processStream
- The heartbeat is a `core.Heartbeat` owned by `processStream`: `hb := core.NewHeartbeat(); hb.Start(ctx, streamHeartbeatInterval)` with `defer hb.Stop()`. The ticker goroutine exits on `ctx.Done()` or `Stop()`, so `defer hb.Stop()` guarantees it ends when `processStream` returns for ANY reason — not just `ctx.Done()`.
- Ticks are consumed by `streamRun.handleTick`, which only emits `still_thinking` while content/reasoning length is unchanged since the previous tick. That silent-stall gate keeps "stream still generating" logging from firing after stuck detection or stream EOF.

### 11. Guardrail Decision Flow (Constitution II.10)
- When `guardrails.ValidateToolCall()` rejects a tool call, the agent invokes `onGuardrail(ctx, payload)` if set.
- The payload includes: `DecisionID`, `Tool`, `Args`, `Reason`, `Category` (terminal/filesystem/network/search/communication), `WorkspaceID`.
- The callback blocks until: user approves (`Allow: true`), user rejects (`Allow: false`), timeout fires (default 5 min, per-model configurable via `guardrail_approval_timeout_seconds`), or context is cancelled.
- If approved with `Persist: true`: the guardrail engine saves an override to the workspace config (`config.yaml`) so future matching calls pass without blocking.
- In automation mode (no user present), the callback is nil and guardrail violations fail immediately with an error tool result.
- The decision store (`assistant/agent.go`, `GuardrailDecisionStore`) provides concurrent-safe Register/Resolve/Remove operations.

### 12. History Normalization (Constitution II.8)
- `NormalizeHistory()`: strips `ToolCalls` when `useNativeTools=false`. Converts `tool` role → `user` role with `tool_call_id` embedded in content (`Tool result [call_N]: <json>`) to avoid Jinja template errors in llama.cpp while preserving call/result association. No auto-nags. Consolidates consecutive same-role messages.
- `SanitizeHistory()`: preserves `role`, `content`, `tool_calls`, `tool_call_id`. Every outbound
  request goes through it — including the tool-support fallback (`retryWithoutTools`) — so
  persisted UI fields on `Message` (`error`, `run`) and reasoning never reach the provider
  (`TestNormalizeHistory_UIOnlyFieldsNeverReachTheWire`, `TestAgent_ToolSupportFallback_SendsSanitizedHistory`).

### 12a. Turn Run Record
- `conversationService.Execute` sets `Message.Run` (`models.TurnRun`) on the turn's user message
  right after the session is initialised (so mid-run checkpoints carry model and start) and stamps
  `duration_ms` and the reported tokens when the agent returns — on success, error and cancel alike.
  Queue time is excluded (the run lane admits the chat before `Execute`). The record rides on the
  message, so `TruncateHistory` cannot misalign it the way an index would.
- Token counts come only from what the provider reports (`ChatResponse.Usage`): the last usage seen
  in a stream is recorded once when it ends, a non-stream response's directly, summed per run in
  `usage.Tracker.ReportedUsage()`. Nothing is estimated; no request option asks for usage (cloud
  OpenAI-style providers therefore report none). `Tracker.InputTokens`/`OutputTokens` are local size
  counts (messages / characters), not tokens.

### 13. Per-Model Temperature and Timeout Overrides
- `ModelConfig.Temperature` (float64) is sent as the request temperature when > 0. 0 = unset: the field is omitted (`omitempty`) so the provider's own default applies. The admin view returns the stored value verbatim (0 stays 0, never a fabricated default); No provider tier carries a temperature default (`agent_defaults` and `provider_defaults` report 0), so the new-model form starts blank and the server's or provider's own default applies; the runtime has no temperature default of its own. (Until 2026-10-21 the local tier pre-filled 0.1, which the form then saved: every local model carried 0.1 although llama-server's own default for Qwen3.6, read from `/props`, is 0.6. Stored values are not touched. A replay of the looping request showed temperature is not what makes a thinking model loop: 9 of 10 loops at 0.1 and at the server default; the unbounded think budget was.)
- `ModelConfig.TimeoutMinutes` (int) overrides `AgentGlobalTimeout` (30 min) per execution. 0 = use default.
- Both are stored in `settings.yml` under `model_overrides.<name>`. Persisted via `writeModelOverrides()` in `registry_handlers.go`.
- Applied by `run.ResolveOptions` (`run/options.go`, the one resolver for chat turns, automations and helpers) through `AgentOptions.ApplyModelConfig`: `cfg.Temperature` → `opts.Temperature`, `cfg.TimeoutMinutes` → `opts.GlobalTimeout`.
- At the LLM request level: `buildChatRequest()` uses `a.temperature` if set (>0), else omits it (no runtime fallback). Recovery temperature escalation only runs when the base temperature is > 0, so it does not run for cloud models left at 0. Llama.cpp server-level `--repeat-penalty`, `--frequency-penalty`, and `--presence-penalty` are set server-side (not in ChatRequest).
- Frontend exposes these as number inputs in the Agent Tuning grid with `title`-attribute tooltips and input constraints (min/max/step).

### 14. executePlan Step Limit and Timeout
- The `executePlan` primitive (shared by the plan-execute loop strategy — the old `execute_plan` tool is gone, SPEC-010) bypasses the standard single-tool-per-turn loop and executes a multi-step plan atomically.
- **Pre-check:** if `len(plan.Steps) > MaxPlanSteps` (default 50), the plan is rejected before any step executes.
- **Plan-level timeout:** the entire plan is wrapped in `context.WithTimeout(MaxPlanDuration)` (default 15 minutes, overridable per-model via `ModelConfig.MaxPlanDurationMinutes`).
- **Per-step timeout:** each step uses `executeSingleToolStep` with the same `ToolTimeout` / `FilesystemToolTimeout` as regular tool calls. If any step times out, the plan aborts.
- **Inline step cap:** after each step, `if i >= MaxPlanSteps → abort` catches any discrepancy between pre-check count and actual iterations.
- **Guardrail checks:** each step runs through `resolveGuardrail` with the configured `GuardrailTimeout` and `GuardrailTimeoutBehavior` (fail-open or fail-closed).
- **Schema validation:** each step's args are validated against the tool manifest schema exactly like the react loop (`validateToolArgs`): required parameters must be present and non-empty. A step that guesses a parameter name (e.g. `file_path` instead of `path`) fails fast with `plan step N: invalid tool call: …` before any tool executes — it never falls through to an empty-value write.
- **Config flow:** `MaxPlanSteps` and `MaxPlanDuration` flow through `AgentOptions ← ModelConfig ← adminTuningDefaults` so users can tune every limit per-model.

### 15. Delegation (sub-agents)

- **Offered** when `AgentOptions.SubRunner` is set and `Enabled()` (a cloud sub-agent model is named), and the run's
  profile lists `delegates`. `delegatingProvider` adds the schema from `manifests/delegation.json`; the profile's
  `ExcludedTools` hides it otherwise. Chats and automations get the app's runner from `run.OptionDeps.SubRunner()`;
  `profile.KindSubagent` runs never do.
- **The schema names the helpers.** Each run is shown its own copy of the tool (`delegateToolFor`) whose `agent` field is
  limited, as an `enum`, to the profile's `delegates`. Told only to use "one of the helpers this conversation offers",
  a model cannot know a name, and a small one invents it: asked to delegate, a local Qwen called its helper
  `general-purpose-reasoner` or `general-purpose-researcher` in 5 of 5 replays, each of which the call check would
  have refused; with the list it chose `web-researcher` every time.
- **Call checks** (`delegate.go`), errors the model can correct:
  - 1–3 tasks (`maxDelegateTasks`);
  - each task has a question;
  - each agent is one the profile lists;
  - at most `maxSubagentsPerRun` (6) tasks per run.
- **Results are text, never an error for the parent.** A busy pool, a refused model and a failed child each appear as
  that task's note (`prompts.Subagent*`), so one helper cannot end the parent's run. Each summary is cut at a
  line/sentence boundary, never inside a character, to its share of the parent's result cap. The share is measured
  JSON-encoded, as `appendToolResult` caps it: a newline or quote counts two characters and markup six.
- **Child options** (`subagentOptions`): resolved as an unattended run, then with no `GuardrailDecisionHandler`, no
  `MemoryStore`, hot memory off and no `SubRunner`. The runner sets the allow list to `internet_search` and
  `fetch_url`, memory off, and `RunNetworkScope` from the parent's context.
- **Child context**: derived from the parent's (cancellation follows), with a fresh run ID, a fresh `usage` tracker
  (`WithNewTracker`) and the unattended stamp. The recording client's state is closed by run ID afterwards.
- **Pool** (`delegation/pool.go`): `agent.subagent_concurrency` slots (default 3, max 10, read live). A task waits at
  most 2 min for a slot, then reports busy; a cancelled parent reports stopped.
- **Events**: `EventSubagent` carries `SubagentEvent{run_id, agent, kind: started|tool_call|done, tool, detail≤160}`,
  emitted through the parent's `notify` and serialised across children. Tool results, reasoning and streamed text stay
  in the child, which keeps up to six children within the replay buffer. The chat observer neither checkpoints nor
  counts it.
- **Prompt**: the child's system message is the core rules plus the helper profile (`prompts.AssembleSystemPrompt`),
  **without the workspace's notes** (AGENTS.md). Its user message is the task plus the context the parent wrote. Nothing
  else from the machine reaches the cloud model.
- **Use helpers**: when the request sets `use_helpers`, the run's profile names `delegates` and the sub-runner is
  enabled (`conversationService.helpersAsked`), `withHelpersNote` appends `prompts.HelpersNote` to the last user message
  of the model's copy of the history, after the local-time note. Nothing is stored or shown; otherwise nothing is added
  and nothing fails. Tests `TestConversationService_HelpersNote`.
- **Record**: `TurnRun.Subagents []SubagentRun{agent, model, status, duration_ms, prompt_tokens, completion_tokens}`.
  Its tokens are not in the turn's own counts.

## III. Technical Architecture

### Component Map
```
automation/executor.go          — task dispatch; its run.Spec → run.ResolveOptions
run/options.go                  — the one resolver: run choice → profile → model config → global default
run/recording.go                — a run's folder, event file and request recording (chat and automation)
assistant/delegate.go           — the delegate tool: schema, call checks, parallel tasks, summaries, nested events
assistant/subrun.go             — the SubRunner port and its request/result/event types
delegation/runner.go, pool.go   — runs a task as a cloud child run; the sub-agent pool beside the run lanes
assistant/agent.go              — Execute loop, sieve, tool processing
assistant/ports.go             — the ToolProvider and Engine interfaces the agent consumes
toolregistry/registry.go       — wires LocalToolRegistry + MCP → provider/engine
toolregistry/tool_provider.go  — MultiToolProvider, CompositeEngine, MCP engine
assistant/stream.go             — streaming compute, FilterStreamingMarkup markup filter
assistant/stream_run.go         — streamRun: the per-turn stream reader, its guards and budgets (split from stream.go, 2026-12-12)
assistant/stream_repetition.go  — looping-reply detection (split from stream.go)
assistant/session.go            — runSession and the loop body; session_finalize.go (how a run ends), session_contenttools.go (tool calls as text)
assistant/tool_exec.go          — tool steps, guardrail resolution, results; tool_exec_plan.go (execution plan), tool_exec_salvage.go (cut-off writes)
assistant/guardrails/           — tool-call guardrail validation
assistant/prompts/              — system prompts, nag prompts, tool manual builder
proxy/client.go                 — HTTP pipe to LLM servers (Chat + Stream)
proxy/history.go                — NormalizeHistory, SanitizeHistory, NormalizeContextSieve
proxy/tool_call_parser.go       — XML-only tool call extraction, ParseError, validation
models/config.go                — ModelConfig with per-model agent tuning fields
```

### Data Flow (single turn)
```
Executor → Agent.Execute()
  → provider.ListTools()
  → check context budget (sieve if needed)
  → computeNextResponse()
    → prepareMessages() → NormalizeHistory()
    → client.Stream() / client.Chat()
    → processStream() or computeNextResponseNonStreaming()
  → handleContentToolCalls() → ParseContentToolCalls()
  → ValidateToolCall() against tool list
  → deduplicate + repetition check
  → processToolCalls() → guardrails.ValidateToolCall() → onGuardrail() (if blocked) → engine.ExecuteTool()
  → append tool results to history
  → check exit conditions
```

### Per-Model Configuration
| Field | Default | Purpose |
|---|---|---|
| `ModelConfig.MaxSteps` | 25 | Max agent loop iterations |
| `ModelConfig.ContextBudget` | 8000 | Char count triggering sieve |
| `ModelConfig.ToolCallFormat` | (empty) | `"native"` to force native tools |
| `ModelConfig.MaxTokens` | 3072 | Per-request token limit sent in `max_tokens` to the LLM |

Provider-specific defaults are defined in `models/tuning.go` (`ProviderTuningDefaults()`) for the numeric rows and `assistant/reasoning/reasoning_param.go` (`providerReasoningCapabilities`) for the reasoning wire, composed in `assistant/agent.go`, and exposed to the frontend via `adminTuningDefaults` in `GET /admin/api/state`. The UI uses these to prefill model forms with reasonable values per provider (e.g. Gemini/OpenAI/NVIDIA/OpenRouter get 8192 output-cap tokens and `native` tools; local models get 2048 prefill tokens and XML text mode).

## IV. Testing Strategy
- Unit tests: `agent_test.go` covers simple execution, tool calls, loop detection, streaming, premature termination, `precededByToolResult`.
- Parser tests: `tool_call_parser_test.go` covers XML format, malformed JSON, missing tool fields, unsupported tags, tool validation, `ParseError.Feedback`.
- Content filter tests: `stream_test.go` (`TestFilterStreamingMarkup`) covers markup detection edge cases.

## V. Constitutional References
- II.4: Unambiguous Tool Boundaries (XML-only)
- II.5: Text-First Tool Interface (native tools for cloud)
- II.6: Token Budgeting & Structural Sieve
- II.7: Natural Task Completion
- II.8: Context-Preserving Normalization
- II.10: Guardrail Decision Flow (user approval for blocked tool calls)

## VI. Shell Session Lifecycle

The shell provider (`internal/shell/terminal.go`) manages persistent bash sessions per workspace.

### Process Group Isolation
Each bash session is started with `Setpgid: true` (`syscall.SysProcAttr`), creating a dedicated process group. This ensures that when the session is terminated, all child processes (running commands) are killed alongside the bash shell — orphaned processes are prevented.

### Stop / Context Cancellation
When the user clicks "Stop Automation" or the agent's context is cancelled:

1. `StopAutomation` calls `cancel()` on the execution context
2. The agent loop checks `execCtx.Err()` on the next iteration and exits
3. If the agent is blocked inside a running shell command:
   - **Tool-level kill (per-Execute):** A kill goroutine started per `shell.Execute` call receives `ctx.Done()` and calls `killAll()` → `syscall.Kill(-pgid, SIGTERM)`. This is the immediate tool-specific kill, not the dispatcher's general force-kill.
   - SIGTERM terminates bash and any running child processes
   - The blocked `stdout.ReadString` returns with an error (pipe closed)
   - `Execute` returns the partial output and a context-cancelled error
   - The agent exits
4. If the shell tool-level kill does not terminate the run:
   - **Dispatcher force-kill (after 30s):** `StopAutomation`'s diagnostic goroutine checks if the run is still active after 30 seconds. If still running and a shell PGID exists, it sends `syscall.Kill(-pgid, SIGKILL)` and removes the run from `activeRuns`. If no shell PGID (network-only run), it logs a warning.
   - This is a secondary safety net, distinct from the per-Execute tool kill.

`HostShellManager` closes a session (idle, recycle, a policy change, shutdown) through `Cleanup`, below, so no background program is left behind.

### Cleanup Sequence
1. Close stdin (signals bash to exit after current command)
2. Wait for bash process to exit (`ps.done` channel)
3. Stop what is left of the process group, the background programs a command started: SIGTERM, then SIGKILL after 2 seconds (`process.StopGroup`; SPEC-006 II.7 item 7). A program that made its own session (`setsid`) is not reached
