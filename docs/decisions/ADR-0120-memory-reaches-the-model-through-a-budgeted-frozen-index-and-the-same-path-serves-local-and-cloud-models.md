---
id: ADR-0120
title: Memory reaches the model through a budgeted frozen index, and one path serves local and cloud models
status: accepted
date: 2026-12-06
subsystems: [memory, agent-loop]
supersedes:
superseded_by:
---

# ADR-0120: Memory reaches the model through a budgeted frozen index, and one path serves local and cloud models

## Context
Measured on 2026-12-06 (audit `docs/audits/2026-12-06-memory-recall-measure.md`, Qwen3.6 on vertex, about 50 facts): every fact that was found came from the automatic recall block, which is a keyword search that does not depend on the model. Every miss was a model-side decision or a retrieval that shared no word with the fact: P6 never searched, P3 stopped after one unrelated hit, P1 got the "latest 8 facts" list without the needed fact in it, and S4 and S5 had the statement in words the question did not share. With 10 facts the latest-facts list rescued a paraphrase; with 50 it does not. So today a fact is found only if the question shares a word with it or the model happens to search with the right word.

Two things already exist and constrain the design: the hot memory block is frozen per run (so the llama.cpp prefix cache is reused) and sized from the model's resolved context budget and workload class (`hotMemoryCharBudget`: 8% of the window local, 5% cloud, 400 to 6000 characters, `internal/core/assistant/hot_memory.go`). The repository has no embedding machinery (searched 2026-12-06).

Whether cloud models do better is **not measured**: every run so far used a local Qwen. The design must work for the local model first, and must not depend on the answer.

## Decision (proposed)
1. **One code path for local and cloud.** The only per-model input is the budget that already exists. No retrieval step is switched on or off by workload class. If a cloud model proves better at searching, it benefits more from the same path.
2. **A frozen index of the saved facts.** After the always-loaded facts, the rest of the hot block's budget carries one clipped line per `on_demand` fact (most used first, then newest), with a count line for any that do not fit ("(+N more, use memory_search)"). It is taken once per run with the hot block, so the prompt prefix is identical on every request of the run. Facts saved during a run show from the next run (as today). Connector chats never get it (as with recall).
3. **Retrieval no longer depends on the model choosing to search.** The index lets the model recognise a paraphrase by meaning from a short list that is all of the store (or the best part of it), which is what rescued P1 at 10 facts. `memory_search` and `session_search` stay as the second chance.
4. **`session_search` skips the current conversation and ranks the owner's own messages above the assistant's.** The current question matches every word and takes a slot; long assistant explanations of the same topic outrank the owner's one-line statement (S4, S5). Needs the conversation id in the tool's context.
5. **Not decided here:** ranked retrieval with embeddings for stores larger than the index budget. It needs its own ADR and the owner's approval (heavy dependency, a second model on the same machine as the chat model). It is considered only if the index fails the eval above the store size the owner actually has.
6. **Dream / consolidation (plan Phase 4) follows the curator pattern:** a deterministic stale/unused sweep first; proposals only; never delete (archive, recoverable); pin; pause; a backup before every run with a rollback; the LLM pass is opt-in and cloud only by explicit opt-in (consolidation plan D3/D4).

## Review fixes (2026-12-06, before the PR)
- **The index must not starve recall.** The first build let the index fill the whole memory cap; recall is sized from what the hot block leaves, so it got nothing (the recall block was in the `p3fb` P2 recording and absent from `p3idx`). The index now stops a fixed `hotRecallReserve` short (a fixed amount, so the head does not change from turn to turn).
- **Untrusted text in every chat's head.** Facts written by an unattended run (`source run:<id>`) are left out of the index, and an index line cannot carry a `<memory>` tag.
- **Usage drift (accepted, noted):** a fact the model answers straight from its index line is never counted as used, so "most used first" slowly favours facts the index serves less well. The user's facts lead regardless; revisit if the store grows.

## Measured (2026-12-06, Qwen3.6 on vertex, one run each, about 50 facts, label `p3idx`)
Before the index (`p3fb`): paraphrases 4 of 7 found, session 1 of 5. With the index: **paraphrases 5 of 7** (P1 and P3, which the latest-facts list never rescued, are found; P2 was found before and missed now), **session 2 of 5** (S5 found), 4 of 4 "never decided" still declined, K1 and K2 found. First-request times were shorter, not longer (15 to 31 s a case against 24 to 42 s), but one run cannot separate that from noise; prompt tokens were not measured.
**The budget cut the index to 32 of 48 facts** on the scratch model, in an arbitrary order (all usage counters were zero), and P2's and P6's facts were in the cut part. The order now puts the user's facts first (P6's is one); coverage of the workspace facts is bounded by the budget share, which is the number to revisit (it is sized for the always-loaded facts and notes). Item 5 (embeddings) stays open for stores larger than the budget.

## Rejected
- **Embeddings now.** No evidence yet that the index fails; adds a resident model and an index to keep in step with edits.
- **Query rewrite per search** (as in hermes-agent). One more model call per search; on a single-slot local server it queues behind the run. ADR-0005 already keeps an extra LLM call off the run path to apply memory. May return as a cloud-only option if measured.
- **Aliases written at save time.** Needs another argument on `memory_update`, which small models drop, and helps only facts saved afterwards.
- **Tuning the weak-match trigger again.** The trigger fires correctly; the list it shows is the weak part (learnings 2026-12-06).
- **Different retrieval for local and cloud.** Doubles the test surface; the local path is the one that must work.

## Consequences
- The prompt grows by up to the existing memory share (8% of the window local, 5% cloud, at most 6000 characters). The cost on a local server is prefill on the first request of a run, then prefix-cache reuse; on a cloud model it is paid tokens per request (cached-prefix discounts are the provider's). **Neither is measured yet:** measure prompt tokens and first-token time with and without the index before accepting.
- The save guidance tells the model to save a normal statement as \`on_demand\` (\`always\` only when the owner says it applies to everything), so a personal preference such as an allergy is an on-demand fact in production too; the eval is realistic on that point, and the index is what puts it in front of the model.
- The block gets a second purpose (always facts plus an index). SPEC-004 sections 4.1 and the hot memory section change when this is accepted.
- Past the budget the index shows the most used and newest facts and says how many are not shown; coverage falls with store size. **The owner's real store size decides whether item 5 is ever needed** (not read: the production store was not opened).
- Check when built: the eval (`scripts/memory-search-eval.py`) twice with the local model and once with one cloud model; P1 and P3 found in both local runs, no K or N case lost, prompt tokens and first-token time reported. Unit tests: ordering, budget clipping, frozen across a run, no index in a connector chat, session search skips the current conversation.
