---
id: ADR-0163
title: A finished widget is kept as a draft until it is added or discarded
status: accepted
date: 2026-12-22
subsystems: [admin-ui, mcp]
supersedes:
superseded_by:
---

# ADR-0163: A finished widget is kept as a draft until it is added or discarded

## Context
A build lives in the core's memory: 30 minutes, the newest 8, gone at a restart. The owner had a globe built, tried it on its card in the chat, took it for saved, and later found it on no board,
under no tab, and could not delete it either (2026-12-22). The card did not say that it was not added, and nothing outside that chat listed it.

## Decision
The Agents stack copies a finished widget to a file of its own, `agent-widget-drafts.json`, by the id of its build.

1. **What a draft holds:** the code, the words it was asked with, the calls it would read. Never a reading. At most 12, versions of a changed widget included; older versions go first, then the oldest.
2. **Where it shows:** its chat card goes on working after the core forgot the build, and the Panels page lists it under *Widgets not added yet*, to open, change, add or discard. It runs only once opened.
3. **How it ends:** adding or discarding it drops every version of it, and stops a change of it that is still being built. Discarding a change that is still being built drops
   only the change. A stopped build leaves no draft; one that failed leaves one with its reason, to try again
   (amended 2026-12-23, ADR-0167).
4. **Not scripts.** A script's build holds the owner's data (its result), so it stays in memory; its card counts down the time left instead.

A saved widget still takes its code from a build or draft by its id: no route takes code (ADR-0159). Listing and discarding are ordinary signed-in requests; adding one with readings still asks for the
passphrase (ADR-0160).

## Consequences
- Code a model wrote is on disk before the owner said yes to it. It is not run by being there: it runs only in the closed frame, and only when opened.
- A sixth file in the stack's folder, listed under Settings, Storage.
- A removed panel, script or source can also be deleted for good (`DELETE /admin/api/agents/changes`), which ADR-0110's ledger did not offer: it drops every entry of that item, and cannot be undone.

## Alternatives considered
- **Save every finished widget as a panel** — a board or a list would fill with tries, and one with readings needs the passphrase first.
- **Keep builds longer in the core** — still lost at a restart, and scripts' data would be kept with them.
- **Only warn on the card** — done as well, but a card in an old chat is not found again.

## Links
- [ADR-0159](ADR-0159-a-widget-is-code-a-model-wrote-run-in-a-closed-frame-that-is-given-no-data.md) · [ADR-0160](ADR-0160-a-widget-is-given-only-the-readings-the-owner-approved-and-only-where-the-browser-keeps-its-frame-closed.md) · SPEC-003 2.146 · SPEC-008 2.44
