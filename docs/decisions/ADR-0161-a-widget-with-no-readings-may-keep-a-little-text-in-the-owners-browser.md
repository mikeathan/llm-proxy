---
id: ADR-0161
title: A widget with no readings may keep a little text in the owner's browser
status: proposed
date: 2026-12-22
subsystems: [admin-ui, mcp]
supersedes:
superseded_by:
---

# ADR-0161: A widget with no readings may keep a little text in the owner's browser

## Context
A widget runs in a frame with no storage (ADR-0159), so a to-do list, a score or a focus timer is gone when the owner leaves the page. The owner asked for the whole list of Feature Builder improvements, this one
among them, on 2026-12-22. ADR-0159 says that a message carrying other data undoes its decision, so this is a decision of its own.

## Decision
We will let a widget **with no readings** ask the page to keep one JSON text of at most 4,096 characters. The frame's shell gives it `widgetMemory.value` (what it saved last, or null) and `widgetMemory.save(object)`.
The page checks the message, keeps the text in this browser's storage under the panel's id (at most 50 widgets, written at most twice a second), and sends it back only to that panel's widget, with the code, at its
next start. Nothing else reads it: it is never shown, sent to the server, or given to a model.

- A widget **with** readings gets none and what it sends is ignored, on both sides of the page: it could otherwise keep the owner's values, and a later version without readings, or a browser that leaks, would have them.
- A draft keeps nothing. A new widget that gets the id of a deleted one starts with nothing. What a deleted widget kept goes at the next page load, so that Undo brings it back whole.
- A new version of a widget is given what the older one kept: that is what makes a change safe to ask for. The builder is told to check it.
- *Forget what it saved* is in the widget's settings on the dashboard.

## Consequences
- A list or a timer survives a reload, in one browser. Another device starts empty.
- What the owner typed into a widget now stays in the browser's storage in plain text, as the page's other preferences do.
- In Firefox a widget can leak what it is given by a `preconnect` lookup (ADR-0159). It could already do that with what the owner types; it can now do it with what they typed last time.
- A change that gives readings to a widget must keep this rule on both sides (`WidgetFrame.vue`, `WidgetBody.vue`).

## Alternatives considered
- **On the server, for every device** — a write that code nobody read can start by itself, kept with the owner's data. Can follow if it is missed.
- **`allow-same-origin`, so the browser's own storage works** — gives the widget the admin page's origin.
- **Also for widgets with readings** — see above.

## Links
- `backend/internal/transport/http/widgetframe/shell.js`, `frontend/src/composables/panels/useWidgetMemory.ts`, `frontend/src/components/panels/WidgetFrame.vue`, `backend/internal/core/widgetsource/widgetsource.go` (`memoryHelp`).
- Amends ADR-0159, Decision 2.
