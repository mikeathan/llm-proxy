---
subsystem: memory
last_updated: 2026-10-26
---

# Learnings — Memory system (SPEC-004)

What was tried and what happened. Read before proposing an approach in this area; add a line when a run,
eval, audit or merged phase teaches something (newest last within each section). Format and rules:
[`README.md`](README.md).

## Dead ends — do not retry without new evidence

- **Tried:** An LLM step that rewrites the task with memory gates before the run → **77–89 s added to every automation run (its prompt never hits the cache)**. **Lesson:** injected memories plus prompt guidance already worked; removed. Evidence: [remove-memory-rewriter.md](../audits/remove-memory-rewriter.md).
- **Tried:** Annotating every task line with matching memories → **46 annotations → sieve fired on turn 1 → repeated steps**. **Lesson:** cap at 5 and require a shared non-stop-word. Evidence: [memory-injection-investigation.md](../audits/memory-injection-investigation.md).
- **Tried:** Prefill or "check memory first" nags to make a model skip an explicit step → **does not beat an explicit instruction**. **Lesson:** change the instruction, not the nag. Evidence: [small-context-memory.md](../PLANS/ARCHIVE/memory/small-context-memory.md).
- **Tried:** Counters and meters in the prompt → **cost tokens, no behavior gain**. **Lesson:** show them in the UI. Evidence: [small-context-memory.md](../PLANS/ARCHIVE/memory/small-context-memory.md).

## Root causes and fixes that held

- **Tried:** `context_budget` at 2 chars/token → **the sieve pruned history at ~1/3 of the real window**. **Lesson:** use 4 chars/token, scaled by the server's own token counts. Evidence: [memory-injection-investigation.md](../audits/memory-injection-investigation.md), [request-size-estimator.md](../PLANS/ARCHIVE/agent-loop/request-size-estimator.md).
- **Tried:** Hot memory injected once, or at a moving position each turn → **later turns lost it, or the KV cache was invalidated every turn**. **Lesson:** per-run snapshot in the head system message. Evidence: [2026-09-30-platform-scan.md](../audits/2026-09-30-platform-scan.md), [small-context-memory.md](../PLANS/ARCHIVE/memory/small-context-memory.md).
- **Tried:** Passing the model's search text straight to FTS5 → **operator words (`OR`) caused syntax errors**. **Lesson:** sanitize FTS5 operator keywords. Evidence: [remove-memory-rewriter.md](../audits/remove-memory-rewriter.md).
- **Tried:** The `memory_update` contract (2026-10-15 review) → **scope/mode silently reset when `keep` is omitted; overlapping facts concatenated; no way to forget**. **Lesson:** tracked as the memory tool contract work. Evidence: [2026-10-15-next-work-analysis.md](../audits/2026-10-15-next-work-analysis.md), [memory-gaps-plan.md](../PLANS/memory/memory-gaps-plan.md).
- 2026-11-18 (`session_search`, SPEC-004 3.5): built as a bounded read of the conversation files (newest first, 100 conversations, 10 excerpts) instead of the plan's FTS5 index, so deleting a chat removes it from search at once and no second copy of transcripts exists; user and assistant messages only (tool output is outside content), the operator's own chats only (not automations or connector chats, whose sender is not the owner); conversations are listed by file time without decoding (`RecentSessionIDs`), so the 100-conversation bound is real. If it proves slow on a workspace with many long chats, measure before adding an index.
- 2026-12-06 (recall measurement, audit `docs/audits/2026-12-06-memory-recall-measure.md`, `scripts/memory-search-eval.py`): with 10 facts the "latest saved facts" list on a miss rescued a paraphrase (P1); with about 50 facts it did not, because `memory_search` matched unrelated facts on shared word stems ("customer", "stored", "out", "hours") and returned them as a hit, so no fallback list appeared and the model concluded nothing was known (Qwen3.6 and Qwen4 both, 2 of 7 paraphrases). The fallback list also never shows user-scope facts once there are 8 or more workspace facts. Tests of recall need a store of realistic size and a separate workspace per run (conversations are not cleared with memories). Do not judge a model by the recall block's results: they do not depend on the model. 0 of 10 "never decided" answers were invented, so an "honest nothing found" wording change (plan Phase 1) is not needed. `session_search` required every word in one message: two of four measured misses shared a word with the statement and are fixed by any-word ranking (SPEC-004 3.6); two shared none and need meaning search. Qwen4's chat template on vertex rejects `reasoning_effort=medium` (400), so a Qwen4 entry with reasoning on fails every run.
- 2026-12-06 (weak-match fallback, SPEC-004 3.7): the cheap first option for Phase 3 — show the latest-facts list after a result that holds under half of a multi-word query's words, and alternate scopes in that list — is built but **not re-measured**; run `scripts/memory-search-eval.py` against a scratch backend before deciding on embeddings. `store.List` orders by `updated_at` at one-second resolution, so facts saved in the same second have no "latest": a test must assert by scope, not by recency.
