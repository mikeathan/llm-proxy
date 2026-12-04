---
id: ADR-0108
title: A source field can divide, and a failing panel card offers Fix in its settings
status: proposed
date: 2026-12-04
subsystems: [mcp, admin-ui]
supersedes:
superseded_by: ADR-0109 (the divide half only)
---

# ADR-0108: A source field can divide, and a failing panel card offers Fix in its settings

## Context
Two things from the 2026-12-04 vertex checks. The saved Jellyfin `movies` read shows RunTimeTicks under the label "Runtime (min)" as 57428160000:
a field has a unit but no scale, and a draft was told never to convert, so the owner had no way to say minutes. And a dashboard card with an error
had no way to ask for help: the owner leaves the card, opens the assistant and types the card's name, and on vertex the model then guessed a
name that is no saved id ("no saved panel garden humidity").

## Decision
- **A field may carry `divide`** (`sources.Field.Divide`, SPEC-008 2.11): each number the path finds is divided by it and rounded to nine significant digits, in
  `pickValue` and in the rows. A list of numbers is divided one by one; text, yes/no and null pass through. It is the owner's, or a draft's, setting
  and never the model's own arithmetic on a reading: `propose_source` says to set `divide` and the unit together. It must be above zero or absent.
  The form has a "Divide by" box in each value's row with one line of help.
- **A failing panel card offers "Fix with the assistant" inside its Settings**, beside Delete, so the face of the card is unchanged. It appears only
  when a piece shows a problem (the server's `failing`, not a kept reading from a quiet sensor) and a workspace is known. It puts one sentence in
  the assistant's message box through the ask panel (`useAskPanel.ask`), for the owner to read and send: the panel's saved id and its cleaned title,
  and none of the problem text, which is a tool's. The assistant then calls `check_setup`.

## Consequences
- A saved read's cache key includes the field, so changing a divide starts clean.
- **An HTTP source row offers the same Fix after its own test fails** (the only health a source has on the Sources page): a secondary button under the test result, with one line of help,
  putting "My "<name>" HTTP source, read "<read>" failed its test. Check what is saved and fix it." in the assistant's box (`fixSourcePrompt`); `check_setup` finds a source by name.
- **A stopped MCP server card offers "Ask the assistant"**, not Fix: no tool changes a server (`check_setup` says "tell the owner to check it under Agents, Tools"), so a Fix button would promise
  what cannot happen. It puts "My "<name>" MCP server is not working. Check what is saved and tell me what to change." in the box (`askServerPrompt`), with a line saying the assistant cannot change a server.
- `ServicePart` and `Field` are rebuilt in places (`Normalize`, the frontend's `readsOf`); a new field has to be copied in each, and a test per place guards it.

## Amendment (2026-12-04, same day): the card picks it, by name
The "Divide by" and Unit boxes in the source form were a poor way to say "minutes": the owner had to know the divisor and type it on each value, and it
was easy to set it on the wrong row. They are gone from the form. A dashboard table card shows a **Show as** menu under a column that reads a saved
source's raw number (every filled cell a number, the largest 100,000 or more, or a conversion already set). The choices are a named table
(`sources.Shows`: minutes from ticks or seconds, hours, seconds from ms, MB, GB, as it is); choosing one calls the step-up route
`POST /admin/api/sources/show-as`, which writes the field's unit and `divide` on the source, the one place a conversion lives, so the assistant reads
the same number. Columns of an MCP tool's table offer nothing. A saved `divide` is kept when a source is edited.

## Alternatives considered
- **A multiplier** — ticks to minutes would need 1.67e-9.
- **Fix as a next-step chip** — pollutes the chat and is not on the card that has the error.
- **Send the Fix sentence without review** — a message the owner did not read would start a run; the box matches the capability lines.

## Links
SPEC-008 2.11, SPEC-003 2.109; ADR-0098, ADR-0105, ADR-0106; `stacks/agents/sources/sources.go`; `frontend/src/components/dashboard/cards/PanelCard.vue`.
