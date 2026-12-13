---
id: ADR-0141
title: Memory consolidation reaches the owner as repeated facts in Clean-up, not as a proposal store or a model pass
status: accepted
date: 2026-12-12
subsystems: [memory]
supersedes:
superseded_by:
---

# ADR-0141: Memory consolidation reaches the owner as repeated facts in Clean-up, not as a proposal store or a model pass

## Context
`docs/PLANS/memory/memory-consolidation.md` (2026-10-04) planned a proposal table, deterministic hygiene, model extraction and merge, a manual run and a review inbox. Since then the Clean-up panel
(2026-12-06) shipped the stale sweep with archive, keep and restore, and the per-chat Memory review (a model proposes, the owner ticks) shipped extraction. The owner asked on 2026-12-12 to finish every
listed item, which this takes as yes to the plan's recommended review-first mode.

## Decision
- **Repeated facts join Clean-up.** `DuplicateGroups` finds long-term and profile facts with the same words (80% shared, same numbers, at least 3 words); the kept fact is always-loaded, then pinned, then most used, then oldest. The owner archives the copies; the archive run is the undo.
- **No proposal table.** The list is computed on read from the facts, so it cannot go stale, and accept is an archive run that already has an undo.
- **No model in this pass.** A merged text would be a new claim written by a model about the owner; the owner can edit the kept fact. Extraction stays the per-chat review; nothing runs on the run path (ADR-0005). The Dream sweep still waits (ADR-0121).

## Rejected
- **A proposals store with accept/reject:** it would duplicate the archive and its undo, and hold a list that can disagree with the facts.
- **An LLM merge pass now:** needs a lane-admitted run, record-replay tests and a diff view for little more than "keep one".

## Consequences
- Two facts that say the same thing in different words are not found; two that differ by a number are left alone on purpose.
- Scan is bounded to the newest 1000 facts of each type.
