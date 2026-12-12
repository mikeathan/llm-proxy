---
status: active
date: 2026-12-11
last_reviewed: 2026-12-12
related_specs: [SPEC-001, SPEC-004, SPEC-005, SPEC-010]
related_plans: [local-and-cloud-inference-performance, run-efficiency-and-convergence]
---

# Core refinement and hardening: plan of action (faster, steadier local and cloud runs)

**Status:** active. The owner asked on 2026-12-11 what to refine in the core logic and then to run the tests that collect the
data and plan the fixes. This page records what was measured (vertex's journal, vertex's recorded requests, a scratch model
server, a scripted test), then the ordered work. It adds no design beyond each step; the plans named in `related_plans`
own the detail.

Labels: **verified** (read in code, or run or computed today) · **plan** (a plan says so) · **inference** (mine, not checked).

## What was measured

All local numbers are for Qwen3.6 35B A3B on vertex (4 slots, 16384 context, prefill about 335 tokens per second).

1. **New chats re-read the whole prompt, and the cause is found.** Journal 2026-12-01 to 2026-12-11: the first call of 42 new chats
   reused 0 of 348,944 prompt tokens (about 17 minutes of waiting). Two real recorded requests from different chats
   (`conv_20261205153826`, `conv_20261205154201`, read through `GET /admin/api/recordings/content/{id}?type=request`) have the
   same tool list and a system message that first differs at `Conversation ID: conv_…`, character 3335 of the 6,325-character system message
   (`prompts/system_prompt.go:21`, the only caller is `chat/conversation_helpers.go:29`). 48% of the system message (3,022
   characters) follows it. The scratch server's own slot log put the match of two such chats at 89.7% (`f_sim_best = 0.897`), so the id sits
   late in the rendered prompt, after the tools (**inference:** Qwen3.6's chat template renders the tools first). The journal's
   07:28:51 call on 2026-12-02 said 0.878 and reprocessed all 7,195 tokens, which fits.
2. **Replay on a scratch server (the same binary and arguments as vertex, port 8099, stopped afterwards):**

   | Request as sent | Reused | Processed | Time |
   |---|---:|---:|---:|
   | A, cold | 0 | 11,118 | 34.7 s |
   | B, another chat, id as recorded | 0 | 11,118 | 34.4 s |
   | A again (the identical request) | 0 | 11,118 | 34.4 s |
   | A, cold, id lines removed | 0 | 11,094 | 34.4 s |
   | B, another chat, id lines removed | **10,627** | **467** | **1.8 s** |

   The slot log of both runs shows every request chose the same slot (id 1 on one server, id 0 on the other), so the chats overwrite each
   other: **verified** from `slot select` lines. Why a 90% match still reuses nothing is **inference**: a hybrid model's state can
   be restored only at a saved checkpoint, and none lies before the id. The replay used requests recorded from Qwen4 chats, sent to
   a Qwen3.6 server, because Qwen3.6 chat recordings were not kept; step 1's journal check is the real acceptance test.
   With the id in, the two chats evict each other, so even repeating the same request reuses nothing. With the id out, a new chat
   reuses 96% of the prompt. **One flag does not substitute:** `--checkpoint-min-step 512` with the id in reused 0 of 11,118 again.
   The first idea (a flag; `--checkpoint-min-step` defaults to 8192) was tested and is wrong. A synthetic prefix test also showed
   the server reuses a shared prefix well when the differing part is last (6,896 of 6,910 tokens).
3. **Follow-up turns are cheap.** 22 first calls of later turns reused 80% (median 1,318 uncached tokens, about 4 s). A scripted
   test (`backend/internal/core/assistant/prefix_stability_test.go`) shows why: within a run every request extends the last; across
   turns the previous turn's user message is rewritten (the save reminder and recall block ride on the current message in the
   request copy only), a small re-read; **a fact saved between turns changes the system message at byte 1084 of 2286**, so the next
   turn re-reads everything. Seen once in 22 follow-ups (`conv_20261203161436`, 10,452 tokens, 0 reused).
4. **Cloud is unmeasured.** deepseek-v4.1-flash: 354 calls, 5.4M prompt tokens, `cached_tokens` always 0 because the provider
   reports none (`models/llm_messages.go:265`); no time to first token is recorded.
5. **The tool list also varies by chat.** The first two recorded Qwen4 chats sent 14 and 37 tools (8,938 and 35,547 characters).
   The cause is not checked; **inference:** the small-window rule or an MCP server that was or was not reachable.
6. **Other recurring problems in the journal (402 warnings and errors, 95 kinds):** a **crash loop with no backoff** (Nemotron 3.5
   Lightning failed to start 50 times at a 10-second cadence, 2026-12-05 20:00:34 to 20:25:44; a Qwen4 start failed on 12-04 with
   `failed to create MTP context`; the Nemotron cause was not read); **54 `reconciled local model serving context … (stale metadata
   corrected)`** for Qwen3.6 (budget 43,692 against serving 16,384; an earlier fix is in `learnings/orchestrator.md`, yet it fires on most
   starts); **61 `critical context pressure - activating physical sieve | chars 3882`** (small number, not looked into); **20 stream
   timeouts and 21 LFM2.5 `did not answer in time`**; **19 `MCP server did not connect | nodeherder`**; 14 shell `exit 1` batches, 7
   `fetch_url` 401, 6 `updatedHistory shorter than llmHistory`.

## Plan of action (in order of importance)

Each step is test first (red, green, refactor), then the repo's gates, then a live check. **P** is the priority.

| P | Step | What to do | Done when | Needs |
|---|------|------------|-----------|-------|
| 1 | **Take the conversation id and context version out of the system prompt. BUILT and MEASURED 2026-12-11 (v0.208.1): chat B reused 7,103 of 7,107 prompt tokens on a scratch server; the vertex journal check and the General-profile eval are still owed.** | Red test in `prompts` or `chat`: two conversations' system messages are equal. Remove the two lines from `BuildSystemMessage`; first check nothing reads them (no tool schema takes a conversation id: grep 2026-12-11; read the one test that names it, `chat/conversation_helpers_test.go`) and whether the model needs the id (if so, put it in the per-turn context note on the user message, as the time note already is). Run the General-profile eval (a prompt change). | Test green; `scripts/prefix-cache-replay.py` on a scratch server shows at least 90% reuse for chat B; then vertex's journal shows new-chat first calls reusing about 6,000 tokens | none; the eval needs a model |
| 2 | **Audit everything else that varies before the end of the first request** [BUILT] | Found and fixed two orderings that followed arrival order instead of name: a module's tools (`toolregistry.Module.Handlers` is a map; `Use` ranged over it, so `newsroom_follow` and `newsroom_watches` swapped places between two requests of one chat, seen in the 2026-12-05 recordings) and an MCP server's tools (offered in the server's own order). Both now sort by name; guards `TestUse_ListsAModulesToolsInNameOrderEveryTime`, `TestPool_ToolsAreOfferedInOneOrderWhateverOrderTheyArrivedIn`, `TestLocalToolRegistry_OffersTheSameBytesEveryTimeItIsBuilt`. Not built, owner decides: tier the tools (always-on built-ins, scoped built-ins, MCP and sources, state tools) so a toggled tool moves less; take saved-panel and setup state out of the `propose_panel`, `check_setup` and `propose_source` descriptions (reverses ADR-0097 to 0099 and 0118; 5, 5 and 3 variants across 34 chats). | The guards pass; a rebuilt registry offers the same bytes | step 1 |
| 3 | **Stop a memory save from re-reading the whole chat** [B BUILT, A NOT BUILT] | ADR-0135. **B (built):** the memory block is frozen for the conversation (the operator's own chat; the session keeps the snapshot) and what changed since rides as a note on the user's message; a fresh snapshot past 6 changes, 900 characters, the cap, another model or an edit to the operator's notes. The index order was part of the cause: it follows use counts that rise after every run that recalled a fact. **A (not built):** keeping each past user message's notes as sent. On recorded requests of two local chats, restoring the notes moves the first break only from message 1 to message 3, a tool result cut at request time (step 3b); the gain looks like about 300 tokens (a bound read off the requests, **not replayed**), the cost about 1,060 characters (time note with calendar) plus 466 (reminder) plus the recall block on every past turn. **Revisit A once 3b is settled: it is small only because 3b breaks first.** | The system message is the same on every turn, a save shows as a note, and the session keeps the snapshot | step 2 |
| 3b | **Older tool results are cut again as a chat grows** | Found while measuring A. The stored session keeps tool results whole (`TruncateHistory` bounds only a last-resort ceiling, pitfall 63); the cut (`...[Truncated]...`) is made at request time by the sieve and the request-size shrinker (`sieve.go:267`, `request_size.go` `cutText`), which size it from the room left, so one old result is cut differently on each turn and the next request diverges there. Inferred, not yet traced on a run: confirm which of the two cut the recorded results. Decide with the owner: cut an old result to one fixed size the first time it is cut, so the same bytes repeat. | A recorded follow-up extends the previous turn up to its new user message | step 3 |
| 4 | **BUILT 2026-12-11 (orchestrator SPEC 1.11): the journal showed one crash loop on 2026-12-05 (133 Nemotron launches, `--mlock` rejected), spaced now, reason shown on the Models page.** **Crash-loop backoff for a local model that will not start** | Test with a fake launcher that fails: starts are spaced (for example 10 s, 30 s, 2 min, then stop for 15 minutes), logged once per change, and the admin page says the model is failing and why. | 50 starts in 25 minutes becomes at most 5; the reason from the llama log is shown | none |
| 5 | **MEASURED 2026-12-11: not a bug; one WARN per server start with the same 43,692 budget the metadata sync applies (learnings/orchestrator.md). Optional: log it at INFO.** **Make the serving-context correction stick** | Find why the warning repeats on most starts (the stored budget 43,692 is not written back), fix it, or lower it to one line per start with the reason. | The warning fires once per real change | none |
| 6 | **MEASURED 2026-12-11, see learnings: 11 of 61 were a stale cloud budget (fixed), 50 are the 16k local window's fixed prefix leaving 3.9k characters of history; the fix is step 8, owner decides the tool trade.** **Read the small-window sieve trigger** | `critical context pressure … chars 3882` 61 times: check the threshold against the model's real window (Qwen4 at 8192, LFM at 16384) so the sieve does not cut early. | A short note in the ledger and, if wrong, a fix with a test | none |
| 7 | **BUILT 2026-12-12 (branch `cache-reuse-turn-log`, not merged): `TokenUsage` now reads DeepSeek's and OpenAI's cache fields (they were dropped, so "always 0" was our parser); `ttfb_ms` and `call_ms` on the usage line, `TurnRun.first_byte_ms`; baseline of tokens in `docs/audits/2026-12-12-cloud-baseline-deepseek.md`, the time-to-first-byte baseline is owed after deploy.** **Measure cloud time to first byte and cached tokens** | Log time to first byte per call and keep it in the run record; read whether the provider has a cache field we drop. | A baseline row for deepseek-v4.1-flash in `docs/audits/` | test first |
| 8 | **NOTHING BUILDABLE LEFT 2026-12-12: reserve (#440), stream counter and shorter schemas (#441) are built; 32k ctx ruled out by the owner; toolsets, the 3,072 reserve, the sieve case and the fixed-size cut all need a model run and the eval is declined ([archived handoff](../ARCHIVE/cross-cutting/small-local-window-room-handoff-2026-12-11.md)).** **Smaller fixed prefix** | Profile-based toolsets for windows of 16k and up (below 16k is built): the 37-tool list is 35,547 characters. | The first request of a chat shrinks by a measured amount with the General-profile eval unchanged | step 1 and 2 first (so the gain is real). **Decided 2026-12-11:** no 32k; the budget measured accurate (sieve fires at the real limit, prefix 7.1-7.3k tokens plus a 5.5k reserve), so the plan is lower reserve, then 3b, then shorter big schemas: `../ARCHIVE/cross-cutting/small-local-window-room-handoff-2026-12-11.md` |
| 9 | **BUILT 2026-12-12 (branch `cache-reuse-turn-log`, not merged): the `llm call usage` line now carries `uncached_tokens`, `reused_pct` and `new_chat`; queries in `docs/guides/prompt-cache-journal-checks.md`; owner reads the journal after deploy.** **Keep the checks from regressing** | Log one line per chat turn with reused and processed prompt tokens (the `llm call usage` line has it; add the chat's first call flag). Keep the prefix tests asserting. Document the journal queries below in `docs/guides/`. | A weekly read of the journal shows new-chat reuse | none |
| 11 | **PART DONE 2026-12-11: the 25 LFM2.5 timeouts were the newsroom watch analysis (thinking cannot be switched off by `enable_thinking`, and the answer was prose); fixed with an explicit zero budget and JSON mode (newsroom SPEC 1.45). **2026-12-12, TRIAGED, CAUSE NOT FOUND: all 39 `LLM stream read error` lines are this same hourly watch analysis (the "20 not LFM2.5's" of 12-11 were these lines too: 21 fall before 12-11 17:00; none before 12-10 22:28), and 1.45 did not stop them (still failing at 07:50 and 08:50 after the 07:14 deploy). One 30-item prompt ran away at 08:50 and finished in 28 s at 09:49, so batch size is not the cause. Built: a timed-out call now reports its content and reasoning character counts in the journal; read them on the next failure (ledger autonomy.md). Edition call read 2026-12-12: same JSON and zero-thinking adapter as the watch (ledger orchestrator.md), nothing left there; open until a failure logs `content_chars`.** **Triage the timeouts** | 20 `LLM stream read error or timeout` and 21 `stack model call failed … did not answer in time` (LFM2.5, nightly 22:00 to 02:00 when the 02:00 network-audit runs on Qwen3.6). **Inference to check:** two models share the GPU, or a call waits behind a long one. Read the journal around five of them; sort into (a) a slow model, (b) a queue, (c) a real hang. | Each kind has a cause and, where code, a test; or a note in the ledger saying it is expected | none |
| 12 | **MEASURED 2026-12-11: expected, no change.** The 19 `MCP server did not connect | nodeherder problem unreachable` lines are four bursts (12-04 18:2x to 18:3x 11 lines, 12-05 08:xx 2, 12-06 08:xx 4, 12-10 12:xx 2), each while the remote server was down for a moment; the leading tools cannot change (`MultiToolProvider` lists local tools first, dynamic ones after, step 2). **Triage the unreachable MCP server** | 19 `MCP server did not connect | nodeherder`. Check how often it is down, and whether a down server changes the tool list a chat sends (step 2). | The leading tools do not change when it is down; the reason is shown on the Agents page | step 2 |
| 13 | **DONE 2026-12-11 (ADR-0136, pitfall 93): it was a real loss.** **Triage a possible history loss** | 6 `updatedHistory shorter than llmHistory` (`chat/conversation_service.go:461` and `:522`, one for a cancel). Find a conversation where it fired and compare the stored history with what the model saw. | A written finding: expected after a cancel, or a bug with a test | none |
| 14 | **PART DONE 2026-12-12: file splits built (session, tool_exec, stream; learnings/agent-loop.md); per-item caps measured a no-op, `parallel_tool_calls` not needed, the stale-results stop has too little evidence (3 lines), the trims eval is declined.** **Result shaping, batching, eval debt, stale-results stop, file splits** | As in the run-efficiency plan (2c): per-item caps for hit lists (M2), `parallel_tool_calls` after checking the server, the 2026-12-08 General-profile trims eval, a structural stop only after counting the monitor's lines in the journal, then the 1.4 to 1.6k-line files. | Each by its own check | gated on 1 to 4 |

Dead ends, do not retry: a `--checkpoint-min-step` flag as the cache fix (tested 2026-12-11: no effect); `maxLength` on free-text tool
arguments; K-cache `q8_0` as a speed fix; a non-streaming cloud fallback; body-first stubbing (built and reverted); removing the
AVAILABLE TOOLS text (deliberate, run-efficiency plan E10).

## Step 1, as built (2026-12-11)

- `prompts.BuildSystemMessage(systemPrompt, useNativeTools, timezone)`: the two lines and their two parameters are gone; the text is
  `<layered prompt>\n\nTimezone: <zone>\n\n<final-answer rule>`, byte for byte what the `noid` replay sent
  (`prompts/system_prompt.go`, one caller: `chat/conversation_helpers.go`). The timezone stays: it is stable per user (its variance
  belongs to step 2).
- Checks before editing, all clean: no prompt, profile or data file, no tool schema, stack or MCP parameter, and no frontend code
  reads or asks the model for the id or the context version. Conversation-scoped tools take the id from the run's context
  (`models.WithConversationID`), not from the model. The only document that named the lines was SPEC-012 §2.4: **edited in place**
  (1.14, changelog) because the sentence described the old text.
- Tests (red, then green): `TestConversationSystemMessage_IsTheSameForEveryConversation` (two sessions with different ids and context
  versions get one system message, and neither contains an id or the words), the existing `TestConversationSystemMessage` no longer
  expects `Conversation ID: conv_1`; six test call sites lost the two arguments (`prompts/system_prompt_test.go`,
  `assistant/request_size_test.go`). `TestFirstChatRequest_FitsAnEightKWindow` still passes (the head is about 50 characters shorter).
- Pitfall 92 added (`docs/architecture/pitfalls.md`).
- **Not done, eval declined by the owner 2026-12-12 (do not ask again):** (a) the General-profile eval (`scripts/prompt-eval.py`) before and after: it needs a scratch backend with its own
  data folder and a model, so it was not built here; the change only removes two lines that no prompt, tool or frontend code
  references. (b) The live check after the owner deploys: in vertex's journal, the first `llm call usage` of each new chat should show
  thousands of `cached_tokens` instead of 0 (the plan's journal query below). **The fix is not proven in production.**
  The replay evidence is for the same bytes but on a Qwen3.6 server with requests recorded from Qwen4 chats.

## How to repeat the measurements

- **Journal** (the owner's user is in group `adm`): `journalctl -u llm-proxy --since 2026-12-01 -o short-iso`. Per-call cache: lines
  `llm call usage | model … prompt_tokens N cached_tokens M`. Prefill time: the llama lines `prompt eval time = … ms / N tokens`.
  New chat: the next `llm call usage` after `Assistant request started | conversation <id>` for an id not seen before.
- **Recorded requests:** `GET /admin/api/recordings` (list), `GET /admin/api/recordings/content/<id>?type=request&max_bytes=6000000`
  (the id has literal slashes and `%20` for spaces). Qwen3.6 chat recordings were not kept; Qwen4 chats and nightly automations were.
- **Scratch server:** `llama-server` with the arguments from `Starting local model` in the journal, on another port, never the
  live one; then `scripts/prefix-cache-replay.py <port> <label> asis|noid <dir>`. Stop it by its PID.

## Step 2, as built (2026-12-11, committed on `prompt-prefix-cache-stability`)

- Tool count varying between chats is the small-window rule (8192-token window gets core tools only), not noise. Presence toggles still to explain: audit tools (`fetch_url`, `get_network_info`, `network_scan`, `audit_start`) absent in 4 of 34 chats (network scope or audit existence?), weather 18/34, `schedule_followup` 12/34, nodeherder integrations 11/34. An unreachable MCP server cannot change the leading tools: `MultiToolProvider` lists local tools first, dynamic ones after.
- Of 33 consecutive cloud-chat pairs on vertex (2026-12-05 sample, inflated by deploys): 13 same process and identical tools, 8 same process and changed, 11 changed across a restart. Description variants were release text edits or embedded counts, apart from the order swap fixed here. Cloud cache use is not reported, so these are not misses by measurement; only 5 local Qwen4 recordings exist.
- Open: the fix is not proven in production; check a deployed chat's tool order across two requests.

## Step 3, as built (2026-12-11, committed on `prompt-prefix-cache-stability`, then reviewed and amended)

- **B built.** `assistant/memory_snapshot.go` (new), `hot_memory.go` (`snapshotHotMemory` restores the chat's snapshot), `recall_memory.go` (the note rides with the recall block and shares its budget), `chat/conversation_service.go` (the session keeps and passes the snapshot), `models/assistant.go` (`AssistantSession.Memory`, `MemorySnapshot`). Tests: `memory_snapshot_test.go` (save, no change, edit and removal, many changes), `TestConversationService_Execute_MemoryBlockIsFrozenPerConversation`, and the across-turns test now asserts the head is equal on every turn. ADR-0135; SPEC memory 3.14; ADR-0120 amended.
- **Measured for A** (`GET` on the recordings API, two local Qwen chats, three consecutive-run pairs; the replay on a scratch server was **not run**, so the loss in tokens is inferred): in 2 pairs the first request of run N+1 diverges from the last of run N at the previous user message, right after the user's own words, because the notes (about 1,060 characters) are gone; restoring them moves the break to message 3 in both. The third pair breaks at message 3 anyway (the truncated tool result).
- **Review fixes (advisor, same day):** connector chats keep per-run memory (they take no note, so a frozen block could never be told stale); an edit to the operator's notes, or another model, takes a fresh snapshot; every run counts the hot facts it sent, as before; the note opens with `ContextNotePrefix` and counts as evidence for index credit; the session GET and rename responses leave the block out.
- **Open:** a memory recall eval of facts saved mid-chat (they now reach the model as a note, not in its index); the fix is not proven in production. Sorting an MCP server's tools before the 128-tool cap (`MaxDynamicTools`) changes which survive only for a server above the cap; none was seen.

## Decision line (step 2)

State in the `propose_panel`, `check_setup` and `propose_source` descriptions: **kept**. It changes only when a panel, source or setup item is saved; removing it would cost the model a tool call to learn what is saved, which costs a local model more than the occasional re-read. Revisit if production shows these descriptions changing more than once per N chats. Tool tiering: on hold.

## Remaining Work

1. #440 (history record, spaced restarts, one-shot fix) and #441 (stream counter, shorter schemas) are merged and deployed (07:14 and 11:12 on 2026-12-12). The PR from branch `cache-reuse-turn-log` (steps 7 and 9 and the stream-error triage) is the next to merge and deploy; its first commit holds steps 7 and 9, its second and third hold step 11's triage (the roadmap edits for 7 and 9 landed in the second).
2. After deploy, the owner's journal checks (queries under Handoff) close steps 1, 4, 11 and 13. The General-profile eval (`scripts/prompt-eval.py`, step 1): declined by the owner 2026-12-12 ("don't ask again"; the choice was left to the advisor review); not built, do not ask for a GPU window again; any change gated on it is not built.
3. Open decisions for the owner: **step 8** (decided, see the small-window handoff; a 16,384-token local window with every tool on leaves the history about 3.9k characters; options: core tools only below a measured prefix share, shorter descriptions for the four largest tool schemas, or `--ctx-size 32768` on vertex); **step 3b** (cut an old tool result to one fixed size the first time it is cut, which also gates 3A).
4. Built, awaiting merge and deploy: step 7 (cloud `cached_tokens` read, `ttfb_ms`) and step 9 (reuse fields on the usage line). Not started: step 14. Step 12 is measured (expected). Step 11's hourly analysis timeouts are triaged, not solved (see its row): read the new `content_chars` and `reasoning_chars` on the next `stack model call failed` line.
5. Owner: say which of the journal findings (4, 5, 6, the Nemotron cause) are known and which are news.
6. **State 2026-12-12 14:30 (branch `post-deploy-journal-checks-2026-12-12`, docs plus one comment fix in `assistant/tool_exec.go`, five commits, NOT pushed; no PR; merge after #442, which is deployed as v0.208.4).** #442 is merged and deployed; its journal checks 1, 2 and 3 are done (audit `2026-12-12-cloud-baseline-deepseek.md`, ledger orchestrator.md), check 4 and step 11 stay open until a watch failure logs `content_chars`. Gates run: `go build`, `go test ./...` (all pass), complexity (no new violation), `npm run test:visual` (603 passed), harness check. **Closed 2026-12-12, nothing waits on the owner but the push:** (a) shorten the static wording of the three biggest tool schemas, or (b) take saved state out of their descriptions (reverses ADR-0097 to 0099 and 0118, helps cache reuse); (a) and (b) and the `"verify results before proceeding"` rule change are **not built** (the General-profile eval is declined by the owner 2026-12-12 ("don't ask again"; the choice was left to the advisor review); not built, do not ask for a GPU window again; decided at the owner's request by the advisor review); copy the fixed `docs/services/llm-proxy.service` to `/etc` (done by the owner 2026-12-12). **Not worth building on the evidence:** a structural stop (3 monitor lines in a month), per-item caps for hit lists (search results under the cap), `parallel_tool_calls` (the server already defaults it by template), a persisted token ratio. First command: `git log --oneline main..HEAD`.

## Handoff

**Owner checks after the next deploy (branch `cache-reuse-turn-log`). 2026-12-12 on v0.208.4: (1) DONE, DeepSeek cache field read; (2) DONE provisional (n 12), in the audit; (3) open, six clean watch runs 09:49-13:50 and no failure since 08:50, so the cause is unknown; (4) DONE, second new local chat reused 90% (ledger orchestrator 2026-12-12).** (1) a cloud `llm call usage` line shows `cached_tokens` above 0 (proves DeepSeek's cache field is now read; if still 0 the provider sends none); (2) add the `ttfb_ms` median and p90 for deepseek-v4.1-flash to `docs/audits/2026-12-12-cloud-baseline-deepseek.md`; (3) the next `stack model call failed` line for the newsroom watch carries `content_chars` and `reasoning_chars`: reasoning above 0 means the model thinks despite the zero budget, a large content count means an endless answer; (4) a new chat's `llm call usage` shows `new_chat true` with `reused_pct` of 90 or more (queries in `docs/guides/prompt-cache-journal-checks.md`).

**Post-deploy checks for the owner** (`journalctl -u llm-proxy --since <deploy time>`; the owner's user is in group `adm`):
- `updatedHistory shorter` count is 0: `journalctl -u llm-proxy --since "<deploy>" | grep -c "updatedHistory shorter"`.
- A new chat's first `llm call usage` shows thousands of `cached_tokens`: `journalctl -u llm-proxy --since "<deploy>" | grep -A1 "Assistant request started" | grep "llm call usage"`.
- The hourly watch analysis answers with LFM2.5 as primary: `... | grep -c "analysis_failed"` is 0, and `grep "stack model call |" | grep "result ok"` shows a `millis` of seconds, not 180000.
- After the stream counter ships (SPEC-005 1.13): `grep -c "token budget exceeded"` stays about 0 (it was 0 for three weeks) and long answers end with `finish_reason length` (then one continuation); `grep -c "char cap reached"` stays 0. `grep -c "no room to continue"` counts local answers delivered as written for lack of window; `grep -c "final answer truncated"` counts length stops. For a cloud model, pair a `stream completed | content_len` line with the `llm call usage` line after it for the cloud bytes-per-token ratio.
- A model that cannot start is launched at most 2 times, then spaced: `... | grep -c "Starting local model"` stays small, and the Models page shows the reason.


- **State (2026-12-11, late):** steps 1 to 3 are merged (#436, v0.208.1). The rest is one PR, #440, branch `core-hardening` from `main`, pushed, not merged, `VERSION` untouched (the release bumps it): `Agent.Execute` returns the caller's history plus an append-only record (ADR-0136, pitfall 93, SPEC agent-loop 1.21; step 13), spaced launches of a model that cannot start with the reason on the Models page (SPEC orchestrator 1.11; step 4), and an explicit zero thinking budget plus JSON mode for the stack's local one-shot calls (SPEC newsroom 1.45; step 11 in part). It was checked on LFM2.5 and on Qwen3.6.
- **Done on vertex's machine:** reads only (journal, `GET` on the admin API, `llama-server --help`) and three scratch `llama-server`
  runs on port 8099 between 17:55 and 18:13 UTC (started and stopped by me by PID; none left). Production check: the service's journal
  holds no line at all for that window (no warnings, errors or model calls: the service was idle), and its own llama-server on
  port 8086 was still running afterwards. I did not measure the GPU load of the scratch runs on it.
- **Checks run (#440):** `go build ./...`, `go test ./...` for the backend and every stack module, `check-complexity`, `check-agent-harness.sh`, `go test -race` on `internal/core/assistant` and `internal/core/llm`, `npm test` and `npm run build` (479 files, 4,398 tests). Measured on scratch servers (own data folder, ports 4011 and 8091, stopped by PID): the first-call cache reuse (7,103 of 7,107 tokens), a main-versus-branch four-turn chat (main lost turn 4's reply when the sieve fired; the branch saved all four), the ADR-0135 recall eval, and the LFM2.5 analysis replay. **Not run:** the General-profile eval, `npm run test:visual`, any change to vertex.
- **Traps:** the two compared recordings have the same size (85,408 bytes) and the same tool list; I confirmed the system message differs at the id and did not diff every later character. The "new chat" count treats an id first seen
  in the journal as new. `request_size_test.go` is unformatted by `gofmt` and was not touched.
- **Steps 2 and 3:** `toolregistry/module.go` and `module_test.go`, `toolregistry/registry_order_test.go` (new), `stacks/agents/mcpclient/pool.go` and `pool_order_test.go` (new), `assistant/memory_snapshot.go` and its test (new), `hot_memory.go`, `recall_memory.go`, `agent.go`, `session.go`, `chat/conversation_service.go` and its test, `models/assistant.go`, `docs/decisions/ADR-0135-*`, its README row, `docs/decisions/ADR-0120-*` (amended), `docs/SPECS/memory.md` (3.14). Production proof needs the owner to deploy.
- **First file to open:** `backend/internal/core/assistant/prompts/system_prompt.go` (the built step 1), then step 2 in the table above.
