---
status: partial
date: 2026-12-06
last_reviewed: 2026-12-06
related_specs: [SPEC-004, SPEC-001, SPEC-007]
constitution_references: [II.12]
related_plans: [memory-recall-and-dream-plan.md, memory-consolidation.md]
evidence: docs/audits/2026-12-06-memory-recall-measure.md, scripts/memory-search-eval.py
---

# Memory recall, option B (meaning-based recall): handoff, 2026-12-06

Replaces the earlier handoff of the same name. Delete this file when option B is decided and built (harvest into the plan first).

## State

- **Merged and deployed:** PR #382 (v0.177.0): any-word `session_search` (SPEC-004 3.6), the weak-match fallback list and the scope-balanced fallback list (SPEC-004 3.7), `scripts/memory-search-eval.py`, the audit.
- **Branch `memory-recall-measure`:** local only; this handoff and the measurement notes are committed locally, **not pushed**. Check `git status` and `git log -3`.
- **Measured 2026-12-06 (step A), Qwen3.6 35B A3B on vertex, scratch backend built from this branch:** the weak-match fallback **works as built and does not rescue a miss at this store size.** Table in the audit, section "Re-measure after v0.177.0".
  - P1, P3, P6 still missed (same 3 of 7 paraphrases as before the change). S2, S4, S5 missed; S1 found; the 4 "never decided" cases declined; K1, K2 found.
  - **Why P1 was not rescued:** the weak-match list did appear (the run shows "Those entries share only some of the query's words") but it holds the 8 *latest* facts of about 50, and the Postgres fact is not among them. With a store of this size the list is a lottery, whatever the ranking rule around it.
  - **P6 (user-scope pistachio fact):** the model never called a search tool; it asked a clarifying question. The fact was in the fallback list in another run, so the list is not the lever for this one: the model has to decide to search.
  - **P3:** one search ("on-call paging out of hours") returned an unrelated hit; the model stopped there.
  - **Session cases:** S2 never called `session_search`; S4 and S5 called it, got a hit, and still answered "not found" (the excerpt needs reading: run the case alone and open the conversation). One run per model is a small sample: an earlier run of the same model found P1, P3 and S2 (files `scripts/p0b-*.json`), so treat single cases as noisy and compare totals.
- **Checks run for this handoff:** the scratch server was started on :4001 (nothing was listening before), stopped after the run, and verified stopped. No code changed in this step.

## What option B has to solve (levers, as first listed; ADR-0120 below picks one)

The needed fact is in the store but the model's query shares no word with it, and the only candidate list we show is "latest 8". Three levers, cheapest first:

1. **Show a better candidate list.** Instead of the latest 8, show a compact **index of every fact** (one clipped line each) when the search is weak or empty. 50 facts at about 15 tokens is about 750 tokens; it grows with the store, so it needs a cap and a fallback (titles only, or the top N by usage). No new dependency, no LLM call at save time.
2. **Make the fact easier to find: aliases at save time.** The model that saves a fact also writes 3 to 5 other ways to ask for it; they go in a searchable field. Cost: one more argument on `memory_update` (small models drop optional arguments, see the memory-eval results), and it only helps for facts saved after it ships.
3. **Embeddings with a local model.** Handles true paraphrases. New heavy dependency, needs an ADR and your approval (AGENTS.md), a model to run on vertex, and an index to keep in step with edits and deletes.

Not a lever: widening the fallback rule again. The weak-match rule already fires; the list it shows is the weak part.

## What hermes-agent does (read-only look at `/Users/mikeathan/dev/hermes-agent`, commit `9efc37608a`)

Only what I opened. Paths are in that repo.

- **Built-in memory is two small files, not a search index** (`tools/memory_tool.py`, `tools/memory_tool_store.py`): `MEMORY.md` (environment facts) and `USER.md` (who the user is), entries joined by `§`, budgets in characters (2200 and 1375, `cli-config.yaml.example` ~1057). Both are **frozen into the system prompt at session start**; mid-session writes go to disk but never change the prompt, so the prefix cache stays intact. Nothing needs searching because everything is always loaded. This is the opposite trade to ours (large store, search on demand) and it explains why they have no paraphrase problem: a bounded store the model can read whole. Relevant to option B lever 1: an always-loaded **short index** is the same idea at our scale.
- **One fact goes to one store.** The review prompt (`agent/background_review.py`, `_MEMORY_ROUTING_BLOCK`, ~line 441) says so because writing both bloated both files (their issue #30220). Same "save only facts grounded in this conversation, never infer traits or turn a one-off request into a standing preference" rule. Worth comparing with `internal/memorycapture` prompts.
- **Background review after a turn** (`agent/background_review.py`, header): a daemon thread forks the agent on a conversation snapshot, asks "should any skill/memory be saved or updated?", under a tool whitelist, inheriting the parent's prefix cache; the main conversation is never touched. `nudge_interval: 10` also reminds the main agent every 10 user turns. Ours is the chat capture path; the fork-with-shared-cache idea matters if capture cost is a concern.
- **Curator** (`agent/curator.py`, `agent/curator_backup.py`, docs `website/docs/user-guide/features/curator.md`): the closest thing to our Phase 4, but for **skills**, not facts. Inactivity-triggered (no cron): runs when idle and the last run is older than `interval_hours` (7 days). A free deterministic sweep (usage counters: stale after 14 days, archive after 30) always runs; the LLM "consolidate overlapping items into umbrellas" pass is **off by default** (`curator.consolidate`). Never deletes, only archives (recoverable); pinned items exempt; pre-run tar.gz backup and `rollback`; usage sidecar with `use_count`, `view_count`, `last_activity_at`, `state`, `pinned`; CLI verbs `status|run|pause|pin|archive|restore|rollback`. This matches the plan's cheap first slice (stale/unused sweep, no model) and adds three things we lack: **pin**, **backup + rollback before every run**, and **pause**.
- **Dreaming is a community plugin, not core** (`plugin-catalog/dreaming.yaml`, `dreamer.yaml`; metadata only, the plugin code is not in the repo). `dreaming` (hsyvy/dreaming-memory) is described as built from the same Anthropic talk our plan cites: every turn kept as a transcript, quick notes, and an **offline dream pass that checks notes against transcripts, resolves changes stated by reference ("she handed everything over", nicknames, "what I said last time"), rewrites a linked wiki plus a short index loaded into every session**; tools `mem_search`, `mem_read`, `mem_write`; the pass runs in a background thread at session start by default and sends transcript excerpts to the configured model. `dreamer` (Cosmonautic1) is different: it replays idle-time session residue into a short "dream" and injects up to 3 insights into the next session; it reads all sessions on the profile unattended. **I could not read either implementation; the descriptions are the only evidence.** Both are listed with a disclosure that they send data to the model, which is the cost our D3 (no cloud models for consolidation) is about.
- **Query rewrite** (`plugins/memory/query_rewrite.py`): any memory provider can rewrite the latest user message into a clean retrieval query with an auxiliary model (`auxiliary.memory_query_rewrite`), capped at 320 characters, with checks against instruction leaks. This targets exactly our P-cases: the model's search words differ from the fact's. One cheap model call per search, no index. A fourth lever for B.
- **Many providers behind one interface** (`website/docs/user-guide/features/memory-providers.md`: Honcho, OpenViking, Mem0, Hindsight, Holographic, Supermemory, ...): they got meaning search by plugging external stores in, not by building it into core. Not our direction (local-first), but the provider list is a catalogue of approaches to read before the ADR.

## Checks made after the measurement (2026-12-06, read-only, scratch data dir)

1. **S4 and S5 are not a self-match bug alone.** The statement of S4 ("the audit with the external assessor ... second week of June") shares no word with the question ("security review by the outside company"), so no word search finds it. The result did spend slots on the current question and on long assistant explanations. S5's statement was found, but the date is in another message. So `session_search` needs: skip the current conversation, rank the owner's messages above the assistant's, and it still cannot bridge a paraphrase.
2. **P6 missed because recall is keyword-only too** (`internal/platform/memory/recall.go`: the message's words, OR-matched, top 3, `internal/core/assistant/recall_memory.go`). User-scope facts are searched, but "foods to stay away from" and "can't eat anything with pistachio" share no word. Also: the eval seeds every fact `on_demand`; a preference like this is normally an `always` fact, which is always in the prompt (`hot_memory.go`). So P6 is partly an eval artifact: check how the save loop routes such facts before counting it.
3. **The budget knob exists.** `hotMemoryCharBudget` already scales the memory block by context window and local/cloud (8% / 5%, 400 to 6000 characters). **No embedding code exists** in the repository. The scratch model was a vertex entry of type `openai`; whether the classifier labelled it local or cloud was not checked (it matters only for the budget share).
4. **Eval caveats:** the question chats of earlier cases stay in the workspace and show up in later `session_search` results (S2's question appeared in S4's result); one run per cell; tool results are not saved in the JSON.

## Proposal: ADR-0120 (status proposed), `docs/decisions/ADR-0120-*.md`

One path for local and cloud, adapted by the existing budget, no per-class logic. (a) A frozen index of the saved facts in the hot block's budget, one clipped line each, most used then newest, with a "+N more" line. (b) `session_search` skips the current conversation and ranks the owner's messages first. (c) Embeddings, query rewrite and aliases are not part of it. (d) Dream follows the curator pattern. (e) Cloud-only logic is not added until a cloud run shows a difference. Number 0120 was the next free one on this branch: renumber if main has taken it.

## Decisions for you

| # | Decision | Recommendation | Why |
|---|---|---|---|
| B1 | Accept ADR-0120: the frozen index as the first lever | Yes | Works without the model choosing to search; no dependency; uses the budget that exists; the latest-facts list rescued P1 at 10 facts, so the model can recognise a paraphrase in a short list |
| B2 | Index always loaded (in the hot block) or only after a weak search | Always loaded, bounded by the existing share | Models skipped searching (P6, S2); a failed search first costs a round trip, which is slower on a local server |
| B3 | `session_search`: skip current chat, rank owner messages first | Yes, build with B1 | Deterministic; needs the conversation id in the tool context (a small interface change: your yes) |
| B4 | Embeddings | Not now; decide after B1 is measured and you tell me how many facts your workspaces hold | Heavy dependency, a second model beside the chat model, and no evidence yet that the index fails |
| B5 | Is cloud better? | Do not assume; run the eval once with one cloud model (needs your key and a yes) and twice more with Qwen3.6 | All current numbers are local; the design is the same either way, so this validates rather than blocks |
| B6 | Cloud-only extras (query rewrite, LLM consolidation) | Not now; consolidation stays opt-in and off for cloud by default (D3) | Extra calls cost latency on a local single slot and money on cloud; add only where measured |
| B7 | Phase 4 first slice | Stale/unused sweep with pin, pause, backup and rollback, no model, separate PR | Deterministic, testable, matches the curator pattern; the review screen is the large part |
| B8 | Facts that are preferences about the user | Check the save loop routes them to `always` | If they do, P6 is solved by the hot block today and the eval should seed them that way |

## Left, in order

1. Your decisions B1 to B8. Nothing is built before B1 and B3 (AGENTS.md: ask before a public-interface change).
2. Build the index and the `session_search` change test-first; extend the eval first (seed preferences as the save loop would, clear question chats between cases).
3. Measure: eval twice with Qwen3.6, once with a cloud model; report prompt tokens and first-token time with and without the index.
4. Separate: Qwen4 `reasoning_effort` 400 and the Nemotron entry on vertex (read-only via the :4001 API with an admin token); the Phase 4 stale sweep.

## Traps

- The eval **deletes every memory in its workspace and the user scope**: scratch backend only. This session's recipe, all under the scratchpad: build to `lp-bin/llm-proxy`, `./llm-proxy auth setup-code --data <dir>`, start `./llm-proxy --data <dir>` (default port :4001; check `lsof -nP -iTCP:4001 -sTCP:LISTEN` first, a client such as a browser also shows up in `lsof -i`), `POST /admin/api/auth/setup {code,passphrase}` (keeps the cookie), `POST /admin/api/auth/reauth {passphrase}`, `POST /admin/api/auth/tokens {name,scope:"admin"}` for the token (`LLM_PROXY_TOKEN`). The model needs two calls: `PUT /admin/api/secrets/keys?provider=openai` with `[{id,name,key,base_url}]` (**needs the reauth cookie**, a bearer token alone gets 403 "needs the passphrase") and `POST /admin/api/models` with `provider: "openai"`, `provider_config {api_key_name, base_url}`. Warm the model first: the first calls on vertex return `starting`.
- The eval JSON does not keep tool results. To see what a search returned, read the run's `events.jsonl` under the scratch data dir (`runs/<workspace>/<model>/<case>/...`).
- `store.List` orders by `updated_at` at one-second resolution: facts seeded in one second have no "latest".
- A "found" verdict is a word check; read the answers in the JSON. Results `scripts/p3fb-*.json` stay untracked, like the earlier `p0*` files.

## First file to open

`docs/audits/2026-12-06-memory-recall-measure.md` (section "Re-measure after v0.177.0"), then this file's hermes section, then `docs/PLANS/memory/memory-recall-and-dream-plan.md` (Remaining Work).
