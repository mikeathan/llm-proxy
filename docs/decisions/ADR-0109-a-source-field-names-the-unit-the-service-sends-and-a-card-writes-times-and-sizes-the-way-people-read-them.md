---
id: ADR-0109
title: A source field names the unit the service sends, and a card writes times and sizes the way people read them
status: proposed
date: 2026-12-04
subsystems: [mcp, admin-ui]
supersedes: ADR-0108 (the divide field and the Show as menu only)
superseded_by:
---

# ADR-0109: A source field names the unit the service sends, and a card writes times and sizes the way people read them

## Context
ADR-0108 let a source field carry `divide`, and v0.165.0 added a "Show as" menu under a table column so the owner could pick "Minutes (from
ticks)". The owner rejected it on 2026-12-04 (vertex): a runtime is a length of time, so the card should write it as hours, minutes and seconds
by its size, for every unit, and nobody should pick a conversion or see a column of raw numbers. The menu also never changed the Jellyfin column
on vertex, and the "Min (min)" heading was a label over ticks.

## Decision
- **A field's `unit` says what the service sends** (`sources.Field.Unit`). A fixed set is understood (package `units`): ticks (100 ns), ns, us, ms,
  s, min, h, d for a time; B, KB, MB, GB, TB (decimal) for a size. Any other text (°C, %) is only a label.
- **A known unit is read into the base unit** (seconds, bytes) in `pickValue` and in the rows (`sources.inBase`), and the reading says the base
  unit (`"unit":"s"`, rows `"units":{"Runtime":"s"}`). The assistant and the card therefore read the same number. `divide` is gone.
- **A card writes it as a person reads it** (`units.Format`, used by `panels` for number, list and table cells): a time shows its two largest
  parts (45s, 29m 54s, 1h 29m, 2d 3h); a size shows one decimal in the largest unit that fits (4.7 GB). A table heading carries no unit for a
  time or a size, since each cell says it. The unit comes from the source's own answer when it gives one (the answer's `units`, or the `unit`
  beside a `values[n].value`), else from the piece or column.
- **No menu, no Show as route, no divide box.** The source form keeps a plain Unit box with one line naming the units. `propose_source` says to
  name the unit the service sends and never convert.

- **A number over a list is its count.** "Films in library" pointed at the list of titles and was refused in v0.165.0; it now shows how many
  there are, so the saved card works without a change. Status and text over a list, and number or status over an object, are still refused.
  `propose_panel` says so.
- **A table sorts by its headings** (ascending, descending, as it came; in the card only, never saved). The view carries each cell's number so a
  time sorts by length, not by its text, and a table holds up to 500 rows so a sort is of the whole list, not of a page.

## Consequences
- A saved field whose unit does not match what the service sends reads wrongly (Jellyfin's "Runtime" saved as `min` over ticks): the owner types
  `ticks` in its Unit box once, or has the assistant draft the read again. A field saved with `divide` loses it (the key is ignored).
- Amends SPEC-008 (2.13) and removes `POST /admin/api/sources/show-as`. The Fix-in-settings half of ADR-0108 stands.
