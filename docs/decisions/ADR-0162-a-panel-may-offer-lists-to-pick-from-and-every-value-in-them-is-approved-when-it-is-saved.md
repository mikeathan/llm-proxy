---
id: ADR-0162
title: A panel may offer lists to pick from, and every value in them is approved when it is saved
status: proposed
date: 2026-12-22
subsystems: [mcp, admin-ui]
supersedes:
superseded_by:
---

# ADR-0162: A panel may offer lists to pick from, and every value in them is approved when it is saved

## Context
A panel's calls are fixed at a step-up save (ADR-0097, ADR-0150), so seeing another device or another period needed another panel. A box to type in would let
whoever uses the signed-in browser choose a tool's arguments without the passphrase, which is what the save exists to prevent. ADR-0097's amendment of
2026-12-05 says a new field of a panel needs a decision; the owner asked for this one on 2026-12-22 ("let's do all in one pr").

## Decision
We will let a panel carry `choices`: at most 2 lists, each naming one top-level argument and 2 to 10 options (words, and the JSON value the argument then has).

- **Saving approves them all.** The save stays step-up and the draft card shows every value, uncut. The most a panel can call is its pieces times its options.
- **A card asks by place, never by value** (`GET /admin/api/panels/data?id=…&pick=1,0`). A place that is not in the list is the first option, and the answer says
  which options it was read with; the card draws that.
- **A saved piece holds the first option in its arguments.** A list sets exactly the pieces whose argument has that value, so a piece on another value stays fixed.
  Whatever reads a panel and does not know of lists reads a real panel.
- **Each pick has its own kept view**, at most 6 beside the first options, so a reading of one device is never kept as another's.
- **A draft is tried with every option** (one list at a time, 3 at once, inside the draft's one time limit), and each option is held to the tool's input schema.
- Buttons keep their own fixed arguments whatever is picked. Widgets and the panels of a drafted board have no lists.

What was picked is kept in the browser, as places, for 50 panels.

## Consequences
- `propose_panel` costs every chat request about 500 characters more (its budget is now 4,000).
- A panel with ten options makes up to ten different calls, each at most as often as the panel's refresh allows.
- One option whose device is silent when the panel is drafted sends the draft back, as one silent piece already does.
- A watch set from a card follows the option shown when it was made.

## Alternatives considered
- **Text to type** — the arguments would no longer be the ones approved.
- **Places in the arguments (`{{device}}`) filled at the read** — any path that missed the filling would send the place itself to a tool.
- **A panel per device** — what there was; six devices were six cards and a quarter of the 24 panels.

## Links
- ADR-0097, ADR-0099 (buttons and their inputs), ADR-0150; `stacks/agents/panels/choices.go`.
