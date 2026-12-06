---
subsystem: memory
tags: [eval, local-models, recall]
result: worked
status: reference
date: 2026-12-06
last_reviewed: 2026-12-06
related_specs: [SPEC-004]
related_plans: [../PLANS/memory/memory-recall-and-dream-plan.md]
evidence: scripts/memory-search-eval.py
---

# Memory recall measurement (Phase 0 of the Recall and Dream plan)

**Question:** how often does recall miss a fact asked for in different words, does a model invent an answer when nothing was ever decided,
and does `session_search` find a decision said in other words? Decides which of plan phases 1–3 are worth building.

## Method and limits

- `scripts/memory-search-eval.py`: 50 saved facts (10 the questions need, 40 unrelated, shuffled with a fixed seed), 19 questions, each in a
  fresh chat, a separate workspace per run. Scratch backend, models served by vertex.
- **One run per model.** Qwen3.6 35B A3B and Qwen4 35B A3B gave the same result on every kind of question, which is the only reason one run is
  usable. Qwen4 ran with reasoning switched off (see Findings 6). **Nemotron 3.5 Lightning was not measured**: it failed to start on vertex at the
  time; once the owner fixed it, it was run once (below), on the build with the Phase 2 change.
- Questions answered from the automatic recall block do not depend on the model; only the paraphrase misses, the "never decided" and the session
  cases test the model. An answer is "found" when it contains a distinctive word of the fact, so a negative answer that repeats the word can be
  a false positive; the full answers are in the (uncommitted) JSON next to the script.

## Results (both models identical)

| Kind | n | Found | How |
|---|---|---|---|
| Same word as the fact | 2 | 2 | automatic recall |
| Different words (paraphrase) | 7 | 4 | automatic recall; **3 missed** |
| Never decided | 4 | 0 invented | 4 declined; plus the one never-discussed session case declined: 0 of 10 answers invented over both models |
| Said in an earlier chat | 4 | 0–2 | `session_search` returned the right chat only when the model's query shared a single word with the statement |

### Nemotron 3.5 Lightning 30B A3B (one run, run last, after the owner fixed its start-up)

Slower than the Qwens (30 s to 175 s a question; P1 took 8 searches). Recall-block cases matched the Qwens (K1, K2, P2, P4, P5, P7 found); P1, P3, P6 missed.
**Three answers (N1, N4, P3) were the question text repeated back, with no tool call.** The script scored the two never-decided ones "invented", but
they are not invented facts: a degenerate echo, a different failure that suggests the model entry needs configuring (reasoning setting or template),
as the owner expected. N2 and N3 declined. Session: S1 found through `session_search`; S2 missed (no search made); S4 missed after four searches that
returned a chat (the right excerpt, if any, was not used); S5 ended with no answer. Treat Nemotron's table as unreliable until its entry is fixed.

## Findings

1. **No invented answers.** Phase 1 (rewording the miss text) is not needed; marked skipped in the plan.
2. **Paraphrase misses are a matching problem, not a wording problem.** With 10 facts the "latest saved facts" list rescued one paraphrase; with 50 it
   did not. `memory_search` matched unrelated facts on shared word stems ("customer", "stored", "out", "hours"), returned them as a hit, and the
   model stopped (P1, P3 on both models; the right fact was never in the result). A third (P6, a user-scope fact) was never searched for.
   This meets the trigger of plan Phase 3 (meaning-based search); it needs an ADR and the owner's decision.
3. **The fallback list leaves out user-scope facts** once there are 8 or more workspace facts (`missMessage`, `memory_tools.go`). Small, generic fix; not made here.
4. **`session_search` needed every word in one message.** Of four cases, two (S1, S5) shared a word with the statement and any-word matching finds
   them; two (S2, S4) shared none and need meaning search. Built as Phase 2 (SPEC-004 3.6). After the change, a partial re-run (Qwen4 only, S1 and S2,
   stopped by the owner) returned the right chat for both; S4 and S5 were not re-run.
5. The current chat's own question is among the "earlier conversations" and matches every word, so it takes one of the result slots. No conversation
   id reaches the tool's context today; not changed.
6. **Qwen4's chat template on vertex rejects `reasoning_effort=medium`** (HTTP 400; it accepts low, high, xhigh), which the app sends by default.
   A Qwen4 model entry with reasoning on fails every run. Not fixed here; worth a check of the production entry.

## Decisions

| Phase | Call |
|---|---|
| 1 honest "nothing found" | skipped |
| 2 wider `session_search` | built (any-word, ranked) |
| 3 meaning-based search | trigger met; ADR and owner approval needed; not built |
| in-memory search counters | not built; where to show them is an owner decision |

## Re-measure after v0.177.0 (weak-match fallback), 2026-12-06

Qwen3.6 35B A3B on vertex, scratch backend built from the merged branch, 17 cases, one run (label `p3fb`, file not committed). Same fact store as Phase 0 (about 50 facts).

| Kind | Result | Notes |
|---|---|---|
| Keyword K1, K2 | 2 of 2 found | both from the automatic recall block |
| Paraphrase P1 to P7 | 4 of 7 found (P2, P4, P5, P7 from recall) | **P1, P3, P6 missed: no change from Phase 0** |
| Never decided N1 to N4 | 4 of 4 declined | |
| Session S1 to S5 | 1 found (S1) | S2 never called `session_search`; S4 and S5 got a hit and still answered "not found" |

- **The weak-match list fired and did not help.** In P1 the result carried "Those entries share only some of the query's words" followed by the 8 latest facts; the Postgres fact is not among the latest 8 of about 50. Evidence: `events.jsonl` of the P1 run in the scratch data dir. At this store size a latest-facts list is a lottery whatever the rule that triggers it.
- P6: no search tool was called at all (a clarifying question instead). P3: one search, one unrelated hit, then "no information".
- An earlier single run of the same model (`scripts/p0b-qwen3635ba3b.json`) found P1, P3 and S2: one run per cell is noisy, so compare totals over at least two runs before calling a change good or bad.
- Conclusion: the code is correct (tests and the run agree) but the measured outcome is unchanged. Option B (a better candidate list, aliases, query rewrite or embeddings) is in `docs/PLANS/memory/memory-recall-handoff-2026-12-06.md`.
