---
id: ADR-0151
title: The Constitution keeps each rule short and the SPECs keep the full terms
status: proposed
date: 2026-12-17
subsystems: [agent-harness]
supersedes:
superseded_by:
---

# ADR-0151: The Constitution keeps each rule short and the SPECs keep the full terms

## Context
`AGENTS.md` makes reading `CONSTITUTION.md` the first step of every task. The file had grown to 105 KB (about 26k tokens);
21 numbered items held 88 KB of it, mostly the audit-by-audit terms of Section I (items 5 to 17) with provenance, residual
risks and bounds. Every task paid for all of it, including backend work that never touches the network audit, and the
`last_reviewed` date and the "proposed, in force only when merged" wording had drifted from what is on `main`.
Spec-driven development in this repo puts behavioural contracts in `docs/SPECS/`; the Constitution is meant to be the law.

## Decision
We will keep every numbered item and its number in `CONSTITUTION.md` (about 700 references cite them), and keep the rule
in one short paragraph: the lead sentence of the items that were already short, and a digest for the items that were not.
The full terms of each moved item go, word for word, into a SPEC that the item links:
SPEC-014 `network-security-terms.md` (I.5 to I.17), SPEC-015 `runtime-and-data-terms.md` (II.3, II.6, II.12 sub-rules),
SPEC-016 `stack-boundaries.md` (IV.6). Nothing was reworded or dropped; a script check compared every original line.
A digest is a pointer to the rule, not a substitute for the terms: before changing code an item governs, read the SPEC section.
A change to a digest or to the terms stays a Constitution amendment after a security review (V.1).

## Consequences
The Constitution is about a quarter of its size, so it can be read every time. The detail is read only by the work it
governs, through the subsystem hub and the SPEC catalogue. A digest can drift from its terms, so an edit to one must touch
the other in the same change. The wording "proposed … in force only when the owner merges" stays in the SPEC text as
provenance; it is not rewritten here.

## Alternatives considered
- **Leave it whole** and rely on the reader to skim: costs about 26k tokens on every task.
- **Delete the provenance and residual-risk text:** loses the reasons the owner approved each exception.
- **Split by section into several law files:** breaks the "6 sections" contract and the 700 `II.3`-style citations.

## Links
- `CONSTITUTION.md`, `docs/SPECS/network-security-terms.md`, `docs/SPECS/runtime-and-data-terms.md`, `docs/SPECS/stack-boundaries.md`
- `docs/SPEC-change-management.md`
