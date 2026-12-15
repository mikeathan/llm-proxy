---
status: active
date: 2026-12-15
last_reviewed: 2026-12-15
related_specs: [SPEC-003, SPEC-008]
related_plans: [sources-and-panels.md]
evidence: Owner request 2026-12-15 (screenshots of the Home board - Garden, Weather, Cheapest fuel, Today - "the aligning of these cards is horrible", "more controls, features, better alignments", "interactive, by the user moving them"); advisor review of the same; code read - DashboardGrid.vue, DashboardCardFrame.vue, PanelCard.vue, PanelPieces.vue, domain/panels.ts (panelCardCols), backend/internal/core/dashboard/dashboard.go (allowedCols 3/4/6/8/12); ADR-0065, pitfall 75
---

# Dashboard cards: content that adapts, and a layout with no ragged edges

**Status:** active (all phases built; harvest and archive once the owner has used it) - P1 to P3 shipped in PR #455; P4 (sections and columns, drag to move) built on branch `dashboard-sections` (SPEC-003 2.130, ADR-0144). Owner chose **B (sections and columns)** on 2026-12-15. Mocks: `dashboard-cards-redesign-mocks/index.html`.

## What the screenshots show (causes, not guesses)

Layout (the grid):
- **Ragged right edges.** `panelCardCols` (`domain/panels.ts:19`) picks each card's width alone, so a row never adds up to 12 columns: Garden (6) beside Weather (8) overflows to two rows; Fuel (8) leaves 4 empty; Today (6) leaves 6.
- **Holes.** The grid is sparse auto-placement and never `dense` (ADR-0065 decision 2, pitfall 75), so the wide Fuel card cannot go under the short Garden card and drops below the tall Weather card, leaving a column of empty space. Fixing holes with `dense` would break "the order stored is the order seen", so a real fix changes either the ADR or the layout model.

Inside the card (`PanelPieces.vue` does not read `DASHBOARD_CARD_SIZE` at all):
- Five stat pieces wrap, so "Today low" sits alone on its own line.
- In Fuel the stats come after a 100-row table; the table's row count sets the card's height.
- Each chart repeats its last value as a big number above it (11.16, 16).
- The temperature chart's end dot sits below the plot instead of on the line (a scale or padding bug: reproduce first).
- Numbers are raw floats (15.732, 13.27, 8.21). An empty table cell is blank, not "-".
- The card has no per-piece order or width, so what the assistant drafts is shown in the order and shape it was written.

## Decision
Layout model **B**: a board is titled sections, a section is columns, a column is a stack of cards. Option A and C are dropped. "Widen the last card of a row" is dropped too: columns remove ragged rows.

## Phases (each its own change, test first; P1 to P3 are frontend only)
**P1 - Card content.** In `PanelPieces.vue` (it ignores `DASHBOARD_CARD_SIZE` today): consecutive `number`/`status` pieces in one `repeat(auto-fit, minmax(9rem, 1fr))` strip; reading order stats, charts, lists, tables, text; numbers formatted by unit (max 2 decimals, separators; reuse `formatNumber`/`readingNumber` in `domain/panels.ts` before adding any); tables show about 8 rows with "Show all N", a sticky header, "-" for a missing value; `xs` shows stats only, `sm` stats and one chart, `lg` everything.

**P2 - Remove a piece, quietly.** No new toggle: the board's existing Edit mode is the gate. Outside Edit a card looks exactly as now. In Edit each piece shows one small x (on hover or focus; always visible on touch) labelled "Remove <piece title>". No confirm dialog: it removes at once and shows the existing Undo notice (`useUndoOffer.around`, the path `saveRefresh` uses, saving through `PanelsService.change`). It edits the panel itself, so it applies on every board the panel is on, and the card says so once. Facts checked: saving a panel is a step-up route (Constitution I.5), so the first removal asks for the passphrase (check how long step-up lasts so several removals ask once); the backend refuses a panel with 0 pieces (`stacks/agents/panels/panels.go:192`, 1 to 8), so removing the last piece offers "Delete the panel" instead; value watches are keyed by source, read and field path (`valuewatch.go`), not by piece position, so removal cannot move a watch onto another piece (test it anyway: three pieces, a watch on the second, remove the first); `KeepReadings` matches by position, kind and title, so the last kept reading of a shifted piece is simply not reused for one refresh.

**P3 - Usable charts.** Read the `dataviz` skill first; search `HostHealthCard`, the network timeline and the newsroom weather band for a chart to reuse. Then: x-axis time labels (start, middle, end; `readableTime` exists), 2 or 3 rounded y gridlines with the unit, a crosshair on hover and focus with a tooltip of time and value, arrow keys step the points, a light area fill, no repeated headline number. Reproduce the end-dot bug in a real browser first (the dot is placed with `top: lastY%` in a box that probably also holds the axis labels).

**P4 - Sections.** Stored layout gains `sections` (name, columns with widths, cards per column); `dashboard.go` validates it; an old board migrates to one section whose cards fill columns in their saved order; drag a card between columns and sections, drag a divider to resize, earlier/later arrows stay (phone: one column); sections can be named, added, removed. New ADR amending ADR-0065 (order is section, column, position); update pitfall 75.

**P4 follow-up - quieter moving (SPEC-003 2.132).** The owner disliked the resting drop boxes and the Move to dropdown. Done: pointer-events drag with a chip, one insertion line and autoscroll (mouse and touch); a Move picker; a section ⋯ menu with an editable title; a live divider readout; an aria-live move announcement. Not built: a "+" between sections (`addSection` only appends).

Acceptance per phase: unit tests, `npm test`, `npm run build`, and a real-browser check (`test:visual` or a Playwright screenshot) because happy-dom does no layout.

## Remaining Work
None. P1 to P3 are SPEC-003 2.129, P4 is SPEC-003 2.130 and ADR-0144. Not done by choice: the charts have no table view beyond the aria label and the arrow-key readout; a per-piece `order`/`span` field was left out (the fixed reading order was enough); the columns of a section are chosen from six presets plus the divider, not a free width field. Checked in a real browser with invented data in the shape of the owner's Garden, Weather, Cheapest fuel and Today panels, not on the owner's own dashboard.
