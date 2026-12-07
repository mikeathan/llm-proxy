---
status: partial
date: 2026-11-30
last_reviewed: 2026-12-06
related_specs: [SPEC-004, SPEC-001, SPEC-007]
constitution_references: [II.12, II.13, V.2, V.3]
related_plans: [memory-consolidation.md, memory-gaps-plan.md, memory-improvements-implementation-plan.md, ../../audits/2026-10-15-next-work-analysis.md]
evidence: scripts/memory-eval.py, scripts/memory-recall.py, backend/internal/core/tools/session_search.go, backend/internal/core/tools/memory_tools.go
---

# Memory: Honest Recall, Wider Session Search, Reviewed "Dream" Consolidation

**Status:** partial (2026-12-06) — Phase 0 measured (`docs/audits/2026-12-06-memory-recall-measure.md`), Phase 1 skipped, Phase 2 built (SPEC-004 3.6); Phases 3 and 4 open.

## Why this plan exists

A recorded talk on Claude's memory (pasted by the owner 2026-11-30; no URL kept) was read against SPEC-004 to see what is still
missing. Most of it we already do. This plan keeps only the three ideas that are not built, with the evidence that would justify
each one, so a later session does not have to re-read the talk.

What the talk claims (taken as the speaker's words, not verified by us):
- A test where one model saved 400+ memory files and earned one badge, while a model that saved nine earned four: fewer, better
  notes beat a big archive; what matters is finding the right one.
- Wrong notes are acted on repeatedly. A "dream" step reads the memory plus up to 100 past sessions, writes a cleaned copy (merge
  duplicates, replace contradicted notes, add new ones), never touches the original, and the operator reviews or discards it. Reported
  result: answers from notes alone went from 13% to 48% over 128 sessions.
- Keyword search misses a decision made in different words; meaning-based search is only worth adding once keyword search stops
  finding things. A good answer cites the file and date, and **says it found nothing** when nothing was decided.
- Save every turn to a long-term store by code (no "should I save this" rule) and curate only a small capped snapshot.

## What we already have (do not rebuild) — verified 2026-11-30

| Idea | Where it is |
|---|---|
| Small capped snapshot loaded every run | `backend/internal/core/assistant/hot_memory.go`; cap 5–8% of the context budget; SPEC-004 §4 |
| Typed facts, `why`, per-fact expiry, reaper | SPEC-004 3.2; `backend/internal/platform/memory/reaper.go` |
| Similar fact is never concatenated; replace or keep both | SPEC-004 §6 (`findOverlappingEntry` in `memory_tools.go`) |
| Per-chat "review for memories" with operator approval | `backend/internal/core/memorycapture/review.go` |
| Whole conversations searchable, with id and day | `session_search`, `backend/internal/core/tools/session_search.go` (SPEC-004 3.5) |
| Usage counters and an "unused" filter | `platform/memory/usage.go`; `GET …/memory/{ws}?unused=true` |
| Eval harness for saving and recall | `scripts/memory-eval.py`, `scripts/memory-recall.py`; guide `docs/guides/memory-testing.md` |

Read `docs/learnings/memory.md` first. Dead ends there still stand: no extra LLM call on the run path (ADR-0005), no memory counters in
the prompt, no nagging prompts.

## Phase 0 — Measure first (no behavior change)

Goal: find out whether a problem exists before building for it. Embeddings are explicitly "measure before adding" in SPEC-004 §4.
- Log, per search, the query, whether it matched, and whether it fell back to "latest saved facts" (`searchMissIntro`,
  `memory_tools.go:193`). Counters in memory like `RecordSearched`; **no DB write on the run path** (memory-system skill).
- Add an eval set to `scripts/memory-eval.py`: save facts, then ask the same thing in different words, and ask about something never
  decided (the "fourth pricing tier" case). Record: found by keyword, found only via the fallback list, invented an answer.
- **Acceptance:** a short audit in `docs/audits/` with the numbers for at least one local and one cloud model. It decides whether
  Phase 3 is needed. Open question for the owner: which models to include.

## Phase 1 — Honest "nothing found"

Today a search that matches nothing shows the latest saved facts for the model to judge by meaning (SPEC-004 §4 Limits). That helps
paraphrases but may lead a model to answer from an unrelated fact.
- Use the Phase 0 numbers. If invented answers appear, change the miss text so it says plainly that nothing was found and that the
  listed facts are only candidates to check, and that a fact that does not answer the question must not be used.
- Same for `session_search` (empty result text).
- **Acceptance:** the "never decided" eval case answers "not found" on the models that invented before; paraphrase cases do not get worse.

## Phase 2 — Wider session search

`session_search` requires **every** query word in **one message** (`containsAll`, `session_search.go:114`) and reads only the newest
100 conversations, 10 excerpts. A decision phrased differently, or spread over two messages, is missed.
- Rank messages by how many query words they contain (any-word match, best first), keep the word cap, excerpt size and the
  owner-chats-only rule. Keep reading the conversation files; **no second copy of transcripts and no index** unless Phase 0 shows
  the 100-conversation window or speed is the problem (learnings 2026-11-18).
- Each excerpt keeps the conversation id and day (the talk's "cite the date" point).
- **Acceptance:** unit tests for ranking and for a message that matches only some words; the Phase 0 set shows more found, no new
  false answers. `go test ./internal/core/tools/`.

## Phase 3 — Meaning-based search (only if Phase 0 says so)

Trigger: a meaningful share of Phase 0 paraphrase misses that a later "latest facts" fallback did not rescue.
- Options to weigh then: a local synonym/alias expansion at save time (cheap), or embeddings with a local model (new dependency,
  needs the owner's approval per AGENTS.md "heavy dependencies"). Write an ADR before building either.
- **Acceptance:** recall eval improves without raising the per-run latency measured in Phase 0.

## Phase 4 — Reviewed consolidation ("dream")

Already designed in `memory-consolidation.md` (proposals, apply modes, review UI, nightly run). The talk adds three design points to
fold into that plan when it is started:
1. **Check notes against what happened.** Compare each fact with the recent conversation files and automation run outputs, so a
   contradicted or out-of-date fact is proposed for *replace*, not only merged with a similar one. Report the evidence (conversation
   id and day) on every proposal.
2. **Work on proposals, never on the original.** Matches the plan's "proposals, not edits"; keep `source: consolidation` provenance so
   a change can be reverted.
3. **A measurable goal.** Define the score before building: the share of recall-eval questions a workspace answers from its facts
   alone, before and after a consolidation run, using the Phase 0 set.
- Reuse the per-chat review approval path (`memorycapture/review.go`) for accept/reject; run it through the run lane, never inline.
- A cheap first slice (no LLM): a "stale or never used" sweep — facts with both usage counters zero for the plan's D3 threshold
  (30 days) shown as *demote or delete* proposals.
- **Acceptance:** per `memory-consolidation.md` phases 0–2, plus the before/after recall score above.

## Decisions for the owner

| # | Decision | Recommendation |
|---|---|---|
| D1 | Do Phase 0 before anything else? | Yes — it may remove Phases 1–3 |
| D2 | Which models does the eval cover? | The default local model and one cloud model |
| D3 | Cloud models for consolidation | Keep `memory-consolidation.md` D4: no by default |
| D4 | Embeddings | Not without Phase 0 evidence and an ADR |

## Risks and non-goals
- Non-goals: saving every turn into a second store, a skill/procedural memory system (owned by `memory-improvements-implementation-plan.md`).
- Risk: the talk's numbers come from its own Pokémon and agent setups; they motivate the design but are not our baseline. Our baseline is Phase 0.

## Remaining Work
- **Done 2026-12-06:** Phase 0 (audit above; Nemotron not measured, run `scripts/memory-search-eval.py` with it), Phase 1 skipped (0 of 10 answers invented), Phase 2 built on branch `memory-recall-measure` (not committed).
- **Phase 3** — trigger met (3 of 7 paraphrases missed on both models; the miss is unrelated stem matches, not wording). Needs an ADR and the owner's approval. A cheaper first step to weigh in the ADR: rank `memory_search` results and show the fallback list when no result matches most of the query's words.
- **Built (v0.177.0, merged):** the weak-match fallback list and the scope-balanced fallback list (SPEC-004 3.7). **Measured 2026-12-06 (audit, "Re-measure after v0.177.0"): no change in P1, P3, P6** — the list shows the 8 latest of about 50 facts, which rarely holds the needed one. Option B (better candidate list, aliases, query rewrite, embeddings; what hermes-agent does) is in `memory-recall-handoff-2026-12-06.md`; ADR-0120 (frozen budgeted index, one path for local and cloud, `session_search` skips the current chat) is **built (v0.178.0)** and measured: paraphrases 6 and 6 of 7, session 2 and 3 of 4 on Qwen3.6 (one model). Left: the cloud measurement, the Phase 4 stale sweep as its own PR, embeddings only if the index fails on a larger store.
- **Phase 4 first slice built 2026-12-06 (SPEC-004 §9, backend only):** archive table, deterministic stale sweep (never used, 30 days, with exemptions), archive/restore by id or run (the archive is the backup), admin API `/stale`, `/archive`, `/archived`, `/archive/restore`. **Built after that (same day):** the review screen (memory panel, Clean up filter), Keep, and counting an index fact as used when the answer read its line (SPEC-004 §9). **Decided, not built:** the scheduled run and its pause switch (ADR-0121; revisit after about 30 days of the screen). **Left:** the evidence-checking and merge proposals (need a model; D3 says local only).
- **Usage-count accuracy (recall stem and context-note fixes, v0.181.0 to v0.183.0): done and checked live 2026-12-07** (handoff, last section). Open only: how many index lines fall under the credit bar.
- Owner decisions: where in-memory search counters would be shown; the Qwen4 `reasoning_effort=medium` rejection (audit finding 6).
