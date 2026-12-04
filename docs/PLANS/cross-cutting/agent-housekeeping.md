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

## Left (owner)
1. Confirm value watches (new scheduled work) are wanted as built: 5 minute floor, 20 watches, 4 checks per tick.
2. On vertex: add a watch on a number (for example Jellyfin's film count), cross the line and see one message; check Undo on a source edit and on a
   removed source with a key (it asks for the key again); leave an item idle and see it listed.
3. The routine chip needs two turns reading the same source read in one chat; check it appears once.
