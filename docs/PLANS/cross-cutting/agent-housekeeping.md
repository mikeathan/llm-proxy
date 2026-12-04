---
status: partial
date: 2026-12-04
last_reviewed: 2026-12-04
related_specs: [SPEC-008, SPEC-003]
constitution_references: [I.1, I.2, I.3, I.5, III.2, IV.6]
related_plans: [feature-builder-discoverability.md]
evidence: Owner, 2026-12-04, accepted six ideas after the Feature Builder review: ledger with undo, idle items, trust check, value watches, a routine chip, chained reads. Constraint: secure, no strain on the service or the models.
---

# Agent housekeeping (v0.167.0, ADR-0110)

**Status:** partial: built on branch `feature-builder-ledger-stale-trust-watch` (one PR); left: owner review, the watch decision and vertex checks.

## Built
All six in one PR, in code, no model call: change ledger with one-step undo; idle tracking with Keep; static trust check; chained reads; value
watches on the stack's loop through the Notify port; the "Make it a routine" chip. Screen: Agents · Tools gained trust findings, a "Follows"
select on a read, Recent changes with Undo, Not used for a while with Keep, and Value watches.

## Redesign (v0.168.0, 2026-12-04)
The owner found the first screen unusable (watch form far from what it watches, undo on the wrong page, one long sources editor). Rebuilt on branch
`agents-sources-watch-undo-redesign`: Watch this on a dashboard number; Undo as a notice plus Recently removed · Restore; idle notes on the item;
Agents · Tools in three parts; HTTP sources as a list with the open source beside it. See ADR-0110 (Placement) and the handoff
[agent-housekeeping-ux-handoff-2026-12-04.md](agent-housekeeping-ux-handoff-2026-12-04.md) for what is left.
