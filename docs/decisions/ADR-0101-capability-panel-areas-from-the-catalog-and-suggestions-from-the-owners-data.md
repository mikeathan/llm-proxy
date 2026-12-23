---
id: ADR-0101
title: The capability panel's areas come from the tool catalog, its suggestions from the owner's own data, and it opens minimal
status: accepted
date: 2026-12-03
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0101: The capability panel's areas come from the tool catalog, its suggestions from the owner's own data, and it opens minimal

## Context
On 2026-12-03 the owner asked that the Files, Network, This computer and Reminders areas of "What I can do here" stop being "hardcoded
static selections" and show what they can do. The panel was a hand-written table of eight lines (`panelTable` in
`backend/internal/core/capabilities/panel.go`), so memory, the newsroom, web search and the terminal were never on it, and its sentences
never named the owner's own things. The owner then rejected a mock with cards, chips and a "For you now" row as "way too noisy" and asked
for a layout that "starts minimal and clean and can be expanded as needed", without pill shapes, and centred on a desktop. The approved mock
is described in the plan [feature-builder-discoverability.md](../PLANS/cross-cutting/feature-builder-discoverability.md), C1 to C7.

## Decision
1. **Areas from the catalog.** Each line of the panel is keyed by the built-in tools behind it, and its area is derived from their catalog
   category (`models.CategoryOf`), with a short per-tool override where a category spans two areas (`host_check` and
   `agent_secrets_check` are This computer; `fetch_url` is The web). Every catalog tool is either on a line or named in `notOnPanel` with a
   reason; a test fails when a new tool is neither, so adding a tool means deciding how the owner sees it. Labels and sentences stay fixed
   words in code: a tool's description is written for the model and is never shown as a line.
2. **An area with nothing to offer is left out.** When every line of an area is off and none has a place to fix it, the area is not shown.
3. **Suggestions from the owner's data, written by code.** A line's further sentences (`more`) are objects `{say, note}`. `say` is what goes
   in the message box: fixed words around addresses, counts and folder paths the owner granted. `note` is shown beside it and never sent: a
   device's name or when something happened. A device name never enters `say` (ADR-0096).
4. **"Worth a look".** The panel carries up to three `look` items: the automations whose latest run failed in the last seven days (a link to
   Automations), new findings in the last audit, and the devices the network audit reports as new (`netaudit.NewDeviceIsNews`, the test behind the
   new-device finding and the Devices card, so they agree). Each is either a
   sentence to send or a screen to open.
5. **Read only when shown, from stores already kept.** The facts come from the workspace's `state.json` (the latest run of each automation;
   the file holds at most 30 runs), the device inventory and the latest audit's findings view, read on the panel's own request. No model
   call, no polling, no new store. A store that cannot be read leaves its suggestions out rather than failing the panel.
6. **A connector's `/can` reply leaves them out.** In brief mode `RenderPanel` drops the look items and the data suggestions, because a
   connector reply leaves the house.
7. **The home opens minimal.** On a roomy screen the empty chat shows a centred column: the heading, one quiet "N things worth a look" line
   when there are any, and one row of plain area names (no outlines; the open one underlined). One area opens at a time beneath the row. The
   sheet lists the areas closed, each with a count.

## Consequences
- A new built-in tool appears on the panel the day it gets a line, and cannot be forgotten.
- Panel open reads up to three more small files for one workspace. The home and the sheet already share one in-flight read.
- The panel's JSON changes: `more` is a list of objects, and `look` is new. The screen is the only reader.

## Alternatives considered
- **A model writes the suggestions.** Rejected: a model call on every panel open, and model text on the owner's screen.
- **Show a tool's description when it has no label.** Rejected: descriptions are written for the model.
- **Cards and chips on the home (the first mock).** Rejected by the owner as too noisy.
- **Read reminders for a count.** Left out: the Reminders stack answers in text, and parsing it is a trap. A typed count needs a stack call
  of its own.

## Amendment 2026-12-12
Built and merged long ago, so accepted. Two additions that keep the rule "minimal until asked": the **sheet** (never the home, whose 1280x720 fit has broken three times) gets a second quiet line, "N need you · Show", the same pattern as "worth a look", listing the lines that wait on the owner with their fix links; and an `asked` entry whose refused tool has a place to be turned on carries `fix_to`. The panel still grants nothing: every fix is a link to the screen where the owner decides.

## Amendment 2026-12-22
The owner asked for examples of what there is to play with, and found the panel "too crowded": every area was a closed line, and an example was two presses away behind a name. This replaces Decision 7.

- **It opens on ideas.** The panel carries `ideas`: six groups by purpose (make something, dashboard, be told, have it done, check, look up), each idea a short title on a sentence that a *ready* line already offers
  (`capabilities/ideas.go`). So an idea is never something this install cannot do, there is one copy of each sentence, and a group with nothing is left out.
- **The home shows six ideas** (the first of each group, then the second), as plain text with no boxes, and "See everything I can do". A phone's home keeps its one button.
- **The sheet shows one section at a time:** Ideas, each area, and *To set up* (the lines that wait on the owner, and what was asked for and refused). The sections are a list at the side on a desktop and one scrolling row on a phone.
  Search goes over the ideas and every area at once, each word in any order.
- Still no cards, chips or pills, which the owner rejected on 2026-12-03.
- **Changed by [ADR-0168](ADR-0168-the-assistant-page-keeps-its-chats-in-the-app-menu.md) (2026-12-23):** the new chat's ideas are small buttons, on a phone too, and the sheet is a window with tabs on a phone. What the panel holds is the same.
