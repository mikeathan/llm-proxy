---
status: partial
date: 2026-12-06
last_reviewed: 2026-12-06
related_specs: [SPEC-004, SPEC-001, SPEC-007]
constitution_references: [II.12]
related_plans: [memory-recall-and-dream-plan.md, memory-consolidation.md]
evidence: docs/decisions/ADR-0120-memory-reaches-the-model-through-a-budgeted-frozen-index-and-the-same-path-serves-local-and-cloud-models.md, docs/audits/2026-12-06-memory-recall-measure.md, scripts/memory-search-eval.py
---

# Memory recall: what is built (ADR-0120) and what is left, handoff 2026-12-06

Replaces the earlier handoff of the same name. Delete this file when the dream slices are done (harvest into the plan first).

## State

- **Merged:** #382 (v0.177.0): any-word `session_search`, the weak-match list, the eval script and the audit.
- **This PR (v0.178.0, branch `memory-index-adr-0120`, off `origin/main` `cec3ca81`):** ADR-0120 accepted and built.
  - **Index of on-demand facts** in the operator chat's frozen `<memory>` block (SPEC-004 3.8, section 4.2): `Store.ListIndex`, `renderIndexSection` in `internal/core/assistant/hot_memory.go`, preview via `PreviewHotMemoryWithIndex`. User facts first, then most used, then newest; inside the existing budget; a fixed `hotRecallReserve` (900 characters, at most a third of the block) stays free so per-turn recall is not starved; facts written by unattended runs (`source run:<id>`) are left out; an index line cannot carry a `<memory>` tag.
  - **`session_search`** skips the conversation it is asked in and ranks the owner's messages above the assistant's at equal score; `models.WithConversationID` / `models.ConversationID`, set in `Agent.toolContext`.
- **Review:** an independent review found that the first build starved recall, put unattended-run text into the head of every chat, and sat on a branch that conflicts with the squash-merged #382. All three are fixed (red tests first for the first two; the branch was rebuilt from `origin/main`).
- **Checks run:** `go build ./...`, `go test ./...`, `go run ./tools/check-complexity/` (no new violations), `./scripts/check-agent-harness.sh`. **Not run:** frontend (no frontend code changed; the preview JSON gained `index_included` and `index_total`, nothing reads them yet), `-race` (no concurrency changed).
- **Measured** (Qwen3.6 on vertex, one scratch backend, 17 cases, table in the ADR): paraphrases 4 to 6 of 7 before the index and 6 and 6 after; session cases 0 to 1 of 4 before and 2 and 3 after; P6 (a personal preference) found in both final runs; the "never decided" cases still declined 8 of 8. A direction, not a proof: one model, two runs.

## Built since (branch, see git for its commit state)

- **Eval label `index`** (`scripts/memory-search-eval.py`): a found fact whose line was in the frozen block (read per question from `injection-preview?model=`) and that no search found is `path=index`; the summary has a `via index` column. Only the syntax and `summarize` on old results were checked: **no live eval run** with the new label.
- **Phase 4 first slice** (SPEC-004 §9, ADR-0121): `platform/memory/archive.go` (sweep, archive, keep, restore, rollback; `reviewed_at` column; the sweep flushes usage first), `handlers/memory_archive_handlers.go`, five routes (`stale`, `archived`, `archive`, `archive/restore`, `keep`), the screen `MemoryCleanUp.vue` (the panel's "Clean up" filter replaced "Unused", and the frontend `unused` view was removed; the backend `?unused=true` list remains).
- **Proposing fix:** `assistant/index_credit.go` counts an index fact as used when the answer holds a word only its line has and the question lacked (also orders the index by use, closing the usage-drift item).
- **Checks:** see the PR; the memory, handlers, app and assistant Go tests, the frontend `npm test` and `npm run build`, the complexity tool and the harness check. **Not run:** `-race`, `test:visual` (no spec covers the memory panel), any live call against a running backend or model, a live eval.

## Not built and open

1. **Cloud measurement: skipped by the owner** (no key can be given). Local numbers stand. To run it later: scratch backend only (the eval deletes memories), add the provider key and the model, then `python3 scripts/memory-search-eval.py <scratch url> <label> "<model name>"` twice.
2. **Dream, next slices:** the scheduled run and pause switch are **decided, not built** (ADR-0121; revisit after about 30 days of use, when few proposals get a Keep). The model passes (check facts against conversations, merge) only after D3. Open: check on a real store that the credit rule does not credit too much or too little (compare Keep presses with archives).
3. **Embeddings** (ADR item 5): only if the index fails on a store larger than its budget. Tell us how many facts your real workspaces hold; that decides it.
4. **Usage drift:** the credit rule was re-measured on vertex v0.180.0 (2026-12-06) and **credited nothing wrong**: the extra counts were per-turn recall (+1 by design) pulling unrelated facts through a stem collision ("one" is stemmed to "on"). Fixed on branch `memory-recall-stem-stopwords` (v0.181.0, **uncommitted**, `Store.RecallQueryFor`, `recall_stem.go`). A replay of vertex's real facts (old vs new recall ids) explained fact 37 too: recall returns three facts and the preview's block budget showed only two. **Live check run on v0.181.0: the stem fix worked (wiki recall empty) but every run still recalled three unrelated facts, because recall also searched the local-time note; fixed in v0.182.0 (`StripContextNotes`, ledger 2026-12-06, pitfall 84). Owed: deploy v0.182.0, then re-run the controls (idle, wiki, hello, math: no count moves; garden and fuel: only their facts).** Earlier plan: the three-question live check on vertex (wiki, garden, fuel) reading counts **40 s after each run** (usage flushes every 30 s); `memory_search` got the same filter in the same PR. Trap: `searched_count` is shared by recall, search and credit.
5. **Elsewhere, unchanged:** Qwen4 `reasoning_effort` 400 and the Nemotron entry on vertex (check read-only through the :4001 API).

## What hermes-agent does (read-only look at `/Users/mikeathan/dev/hermes-agent`, commit `9efc37608a`)

Only what I opened. Paths are in that repo.

- **Built-in memory is two small files, not a search index** (`tools/memory_tool.py`, `tools/memory_tool_store.py`): `MEMORY.md` (environment facts) and `USER.md` (who the user is), entries joined by `§`, budgets in characters (2200 and 1375, `cli-config.yaml.example` ~1057). Both are **frozen into the system prompt at session start**; mid-session writes go to disk but never change the prompt, so the prefix cache stays intact. Nothing needs searching because everything is always loaded. This is the opposite trade to ours (large store, search on demand) and it explains why they have no paraphrase problem: a bounded store the model can read whole. Relevant to option B lever 1: an always-loaded **short index** is the same idea at our scale.
- **One fact goes to one store.** The review prompt (`agent/background_review.py`, `_MEMORY_ROUTING_BLOCK`, ~line 441) says so because writing both bloated both files (their issue #30220). Same "save only facts grounded in this conversation, never infer traits or turn a one-off request into a standing preference" rule. Worth comparing with `internal/memorycapture` prompts.
- **Background review after a turn** (`agent/background_review.py`, header): a daemon thread forks the agent on a conversation snapshot, asks "should any skill/memory be saved or updated?", under a tool whitelist, inheriting the parent's prefix cache; the main conversation is never touched. `nudge_interval: 10` also reminds the main agent every 10 user turns. Ours is the chat capture path; the fork-with-shared-cache idea matters if capture cost is a concern.
- **Curator** (`agent/curator.py`, `agent/curator_backup.py`, docs `website/docs/user-guide/features/curator.md`): the closest thing to our Phase 4, but for **skills**, not facts. Inactivity-triggered (no cron): runs when idle and the last run is older than `interval_hours` (7 days). A free deterministic sweep (usage counters: stale after 14 days, archive after 30) always runs; the LLM "consolidate overlapping items into umbrellas" pass is **off by default** (`curator.consolidate`). Never deletes, only archives (recoverable); pinned items exempt; pre-run tar.gz backup and `rollback`; usage sidecar with `use_count`, `view_count`, `last_activity_at`, `state`, `pinned`; CLI verbs `status|run|pause|pin|archive|restore|rollback`. This matches the plan's cheap first slice (stale/unused sweep, no model) and adds three things we lack: **pin**, **backup + rollback before every run**, and **pause**.
- **Dreaming is a community plugin, not core** (`plugin-catalog/dreaming.yaml`, `dreamer.yaml`; metadata only, the plugin code is not in the repo). `dreaming` (hsyvy/dreaming-memory) is described as built from the same Anthropic talk our plan cites: every turn kept as a transcript, quick notes, and an **offline dream pass that checks notes against transcripts, resolves changes stated by reference ("she handed everything over", nicknames, "what I said last time"), rewrites a linked wiki plus a short index loaded into every session**; tools `mem_search`, `mem_read`, `mem_write`; the pass runs in a background thread at session start by default and sends transcript excerpts to the configured model. `dreamer` (Cosmonautic1) is different: it replays idle-time session residue into a short "dream" and injects up to 3 insights into the next session; it reads all sessions on the profile unattended. **I could not read either implementation; the descriptions are the only evidence.** Both are listed with a disclosure that they send data to the model, which is the cost our D3 (no cloud models for consolidation) is about.
- **Query rewrite** (`plugins/memory/query_rewrite.py`): any memory provider can rewrite the latest user message into a clean retrieval query with an auxiliary model (`auxiliary.memory_query_rewrite`), capped at 320 characters, with checks against instruction leaks. This targets exactly our P-cases: the model's search words differ from the fact's. One cheap model call per search, no index. A fourth lever for B.
- **Many providers behind one interface** (`website/docs/user-guide/features/memory-providers.md`: Honcho, OpenViking, Mem0, Hindsight, Holographic, Supermemory, ...): they got meaning search by plugging external stores in, not by building it into core. Not our direction (local-first), but the provider list is a catalogue of approaches to read before the ADR.

## Traps

- The eval **deletes every memory in its workspace and the user scope**: scratch backend only, never :4001 of a real install. Recipe used here, all under the scratchpad: build to `lp-bin/llm-proxy`; `./llm-proxy auth setup-code --data <dir>`; start `./llm-proxy --data <dir>` (default :4001: check `lsof -nP -iTCP:4001 -sTCP:LISTEN` first, a browser also appears in plain `lsof -i`); `POST /admin/api/auth/setup {code,passphrase}`; `POST /admin/api/auth/reauth {passphrase}`; `POST /admin/api/auth/tokens {name,scope:"admin"}`. Warm the model first (the first calls on vertex return `starting`). Before killing a server, read its command line.
- The memory block is injected into the request copy only: the stored session holds the plain system message. To see the index a run received, search the run's `recording.jsonl` under the scratch data dir for "Other saved facts". The eval JSON keeps no tool results.
- `ListIndex` and `List` order by `updated_at` at one-second resolution: facts seeded in one second have no order beyond the id.
- The memory cap is small (a few thousand characters): on the scratch model the first build listed 32 of 48 facts. Size the index share against real stores before raising it.
- Results `scripts/p0*.json`, `p3fb`, `p3idx`, `p3r1`, `p3r2` stay untracked; the ADR has the table.

## First file to open

`docs/decisions/ADR-0120-memory-reaches-the-model-through-a-budgeted-frozen-index-and-the-same-path-serves-local-and-cloud-models.md`, then SPEC-004 section 4.2, then `docs/PLANS/memory/memory-recall-and-dream-plan.md` (Remaining Work).

## Try the v0.182.0 fix (recall ignores the context notes), owner steps

Branch `memory-recall-time-note-finding`, PR title "Memory: per-turn recall searches the user's words, not the context notes (v0.182.0)". Merge, then deploy to vertex (the owner deploys; no SSH from here).

1. **Check the version:** `curl -s http://vertex.local:4001/admin/api/version` shows `v0.182.0`.
2. **Control runs, in the assistant chat on workspace-1** (a new chat each, wait 40 s after each reply, because usage flushes every 30 s): "What is a wiki, in one sentence?", "Hello", "What is 12 times 12?". Then Memory > the fact list: **no fact's used count should have gone up** (before the fix each run raised three, always including the NodeHerder MCP fact). Leave the page idle for 40 s first and note the counts as the baseline.
3. **Still recalls:** ask "Where do the fuel prices come from?" and "Where do I see my garden temperature?" (new chats). Only the facts about fuel/postcode and the garden panel should rise, by one each.
4. **Scripted version** (needs `LLM_PROXY_TOKEN` in the shell, an admin token): `python3 -I <scratchpad>/ctl.py` shape: `evallib.Backend('http://vertex.local:4001').ask('workspace-1', '<conv id>', '<question>', 1)`, then `GET /admin/api/memory/workspace-1` before and 40 s after; compare `searched_count`. The earlier scripts are in the session scratchpad only; the shape is in the ledger entry.
5. **See what a run really got:** `GET /admin/api/recordings` lists runs; `GET /admin/api/recordings/content/<id>` on the newest and search for `recalled_memory`. For "What is 12 times 12?" there should be none. The injection preview alone cannot show this.
6. **Unit level (no vertex):** `cd backend && go test ./internal/core/assistant/ -run 'TestRecall_SearchesTheUsers|TestStripContextNotes'` and `go test ./internal/core/assistant/prompts/`.

Pass: steps 2 and 5 show no recall for topic-less questions and step 3 still recalls. Fail signs: counts still rise on wiki/hello/math (the note is still reaching the query: check `recallFacts` in `recall_memory.go`), or a topic question recalls nothing (the strip cut too much: the message must not contain a paragraph that starts with "[Context for this message, not written by the user.").
Test chats left on vertex (`live-check-*`, `ctl-*`) can be deleted from the chat list.
