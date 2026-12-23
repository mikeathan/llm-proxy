---
id: ADR-0174
title: A panel ranks and totals its rows itself, and says what it left out
status: accepted
date: 2026-12-23
subsystems: [mcp, agent-loop]
supersedes:
superseded_by:
---

# ADR-0174: A panel ranks and totals its rows itself, and says what it left out

## Context
Every script request in the journal was "the N largest", "a table of" or "list these values", and the one saved script is a top 5. A build takes minutes, runs written code, and "it ran" does not mean the sum is
right. The owner asked for builds that work on small local models, and for a repair only where nothing is guessed (2026-12-23).

## Decision
- **A piece that reads rows has `sort`** (a path in each row, a leading `-` for the largest first) **and `top`** (1 to 50); **a number piece has `total`** (`sum`, `avg`, `min`, `max`, `count`) of `value` in each
  row. Our code does it on the whole list at each refresh (`stacks/agents/panels/rank.go`): order, then cut, then add up.
- **The simple form takes them by the name of a key** (`panels.Compose`, `compose_rank.go`). Which list has the key is found in the answer. In that form a total is of all the rows, also beside a top 5.
- **Nothing is chosen where two things could be meant.** Several numbers to total, several lists to count, a name no row has: refused with the names there are. A named value that is missing is never replaced by
  the only other number.
- **A row without a value is not a zero.** It goes last, is left out of a total, and the piece says how many (`note`). "12 films" and "1,234" are not read as 12 and 1. "1917" among titles sorts as a title.
- **Rows in different units are refused**, not added or compared. A sum too large to write is a problem on that piece, not a broken panel.
- **What a draft says loosely of a source is settled where it is exact:** a saved source's own name stands for its tool, a source with one read needs none named, a chart with one column has its value there. It is
  settled before the checks of what may be read, so a short name opens nothing. This is not a repair of a tool's name (ADR-0173 forbids that): "Jellyfin", "jelly" or an MCP tool without its server stay refused.
- **A draft's `top` with a `sort` says which end it keeps:** `-key` for the largest or `+key` for the smallest. A bare key is refused: "sort by play_count, top 5" was drafted for the five most played and gave the
  five least played, on a card that looked right. A saved piece keeps the one form (`-key` or `key`), and a whole list may be sorted by a bare key.
- **More that the answer itself settles** (`panels/fill.go`): a path without the envelope around the data ("items" for `answer.items`) when only one place ends so; a text or status over a list becomes a table or a
  list; a rank column that none of the rows seen has is left out of a sorted table; a piece of the same tool without arguments takes the panel's. The second and third are told to the model. A column missing under
  any other name is still refused, and an empty list settles nothing.
- The same settling holds for a panel, a board's panels and a widget's readings (`settlePieces`).
- Amended 2026-12-23, from rankings a small model lost: a piece that shows rows and points at an object with one list in it means that list; the path of one row ("items[0].name") is the row's key in a column, a label or a value
  (`FillParts`); a list of records without a label is a table, and one that cannot be is refused, since a record drawn as its own JSON is no reading; a panel tool nobody has gives its arguments to the one tool its pieces all name
  (`settleTool`); `total: count` beside pieces with one list is a number piece of that list. A sum beside pieces is refused with the piece that would make it, and a path to no list with the lists there are. A `top` without a `sort` is
  told to the model as no ranking. The bare word "source" stays refused as a tool, also when one source has the read: it is not a name.
- Amended 2026-12-23, **a path in another notation is read** (`pick/foreign.go`): JSON Pointer (`/answer/items`), JSONPath (`$.answer.items`) and jq (`.answer.items[]`) each say one place, so they are written as ours. Only where the path as given reads
  nothing, since a key may hold those signs; a search or a filter (`..`, `?(`, `|`) is not translated. It holds for panels, boards, a script call's fields and saved MCP reads, not for a drafted HTTP source, which is never read when it is drafted.
- Amended 2026-12-23, **a layout refused twice is dropped, and the panel is built from the tool's answer** (`propose_plainer.go`). The first refusal says what to correct. A small model sends the same fault again, though its draft also holds the simple form:
  the tool, its arguments, what to sort by. The second refused draft over the same call within an hour is built from that form, asking for the values that the layout named. The card says so in a `note`, with what the answer did not have, and the model is told to
  say it too. The note is ours: one that a model writes is discarded, and it is not saved with the panel.
  Still refused: a call that may be answered with a question (ADR-0175), pieces of another tool or with other arguments, buttons, choices, a widget, a rank that nothing orders, and pieces that one order and one total cannot say: two rankings, rows in order beside all of them, or a total beside
  other pieces, of the first rows only or of a value it does not name. A single total is kept, and so is a piece's own order. A draft without pieces has no layout to lose, so it is not tried again. Which call was lost is remembered as in ADR-0175, for no chat in
  particular: at worst a panel is built plainly at the first fault, and its card says so.
- Amended 2026-12-23, **the path of one value written beside the tool, with no piece round it, is that piece** (`panels.OneValue`), with the `unit` and `time` beside it. Only where the answer has one plain value there and the draft asks for no keys, ranking or
  total: small models also write a topic or the tool's own name there, and are then given the whole answer as before. It was dropped without a word, and a panel of a temperature showed "Status: ok".

## Consequences
- `propose_script_source` says that ranking and totals need no script. A join, a change over time and grouping still do.
- A total cannot be watched (`watchTarget`): a watch reads one field.
- A list that a service cuts into pages is totalled as far as the answer goes; the panel cannot know of the rest.
- Three new arguments cost prompt room in every chat; the room came from shorter descriptions, not from the guard's numbers (`TestToolRoomEval`).

## Alternatives considered
- **Better scripts.** The logged requests needed none, and no check sees a wrong sum.
- **An expression language in a path** (`sum(items.size)`). One more grammar for a small model to get wrong.
- **Read a number out of a text** ("12 films"). Right until it is "12 of 40".
- **Guess the path from its last word in any case**, or build the plain panel at the first fault. The model often corrects itself, and then has the layout the owner asked for.
- **Take a missing value as zero.** It puts an unknown film at the bottom as if nobody had watched it.

## Links
- SPEC-008 2.51, 2.53, 2.54; ADR-0172; ADR-0173; plan `docs/PLANS/cross-cutting/solid-assistant-builds.md`; learnings `mcp.md` 2026-12-23.
