---
id: ADR-0121
title: Stale facts are archived only on the owner's approval, and no scheduled sweep is built until the proposals have run for a month
status: accepted
date: 2026-12-06
subsystems: [memory]
supersedes:
superseded_by:
---

# ADR-0121: Stale facts are archived only on the owner's approval, and no scheduled sweep is built until the proposals have run for a month

## Context
The first slice of the plan's Phase 4 (SPEC-004 §9) proposes facts that were never used and untouched for 30 days, and archives them on the owner's say. Two follow-ups were open: a scheduled run with a pause switch, and the review screen. The sweep's evidence is a usage count, and a fact the model answers from its index line (SPEC-004 §4.2) is never fetched, so it was never counted: the sweep proposed facts in daily use. A scheduled run would act on that evidence with nobody looking.

## Decision
We will keep the sweep **propose-only**: it never archives by itself. The owner reviews the list in the memory panel (Clean up) and archives, keeps or restores facts; every move is recoverable.

We will make the evidence honest rather than rely on review alone: when a chat run ends, an index fact whose line the answer used counts as used (`creditIndexAnswer`: the answer holds two distinctive words that only that line, as the model saw it, has, and that the question, the recalled block and the tool results of the run lacked). The first build credited on one word of the full fact and over-credited on vertex (learnings 2026-12-06), so the rule is strict: a wrong credit hides a stale fact, a miss only proposes a fact in use, and Keep answers that.

We will **not build a scheduled run or a pause switch now**. The list is computed when the screen opens, so a schedule that only proposes adds nothing, and one that archives unattended needs evidence that the credit rule does not retire facts still in use. We have none: it ships with this change. The revisit trigger is about 30 days of use in which the Clean up list shows few facts the owner wants to keep (count "Keep" presses against archives). If it is met, the schedule goes in the central background coordinator with a persisted pause setting, runs when idle and the last run is older than a week, and archives under a run id the owner can undo.

## Consequences
- Nothing leaves memory without a click, so a wrong proposal costs a click, not a fact.
- The credit rule is a heuristic on text: a fact answered in words that share nothing distinctive with its line is still proposed; Keep stops that for a month.
- "Keep" and a restore are recorded as `reviewed_at`, not as an edit, so they do not move the fact in the index's newest-first order.
- The pause switch question is moot until a schedule exists.

## Alternatives considered
- **A nightly archive with a pause switch** — acts on unproven evidence with nobody reading it; the cost of a wrong archive is a fact silently missing from answers.
- **A scheduled run that only proposes** — the screen already computes the list on open; nothing would read the proposals between visits.
- **An LLM pass to judge staleness** — needs a model per fact and the consolidation plan's D3 (no cloud models) leaves only a local one; deterministic counts first.
- **Counting every index line as used each run** — makes the counter meaningless: every listed fact would look used.

## Links
- SPEC-004 §9; plan `docs/PLANS/memory/memory-recall-and-dream-plan.md` Phase 4; ADR-0120; the existing "Keep" on idle sources and panels (`components/agents/IdleNote.vue`).
