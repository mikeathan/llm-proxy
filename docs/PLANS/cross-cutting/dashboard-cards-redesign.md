---
status: partial
date: 2026-12-15
last_reviewed: 2026-12-15
related_specs: [SPEC-003, SPEC-008]
related_plans: [sources-and-panels.md]
evidence: Owner request 2026-12-15 (screenshots of the Home board - Garden, Weather, Cheapest fuel, Today - "the aligning of these cards is horrible", "more controls, features, better alignments", "interactive, by the user moving them"); advisor review of the same; code read - DashboardGrid.vue, DashboardCardFrame.vue, PanelCard.vue, PanelPieces.vue, domain/panels.ts (panelCardCols), backend/internal/core/dashboard/dashboard.go (allowedCols 3/4/6/8/12); ADR-0065, pitfall 75
---

# Dashboard cards: content that adapts, and a layout with no ragged edges

**Status:** partial - P1 to P3 built on branch `dashboard-cards-redesign` (PR open); P4 not started. Owner chose **B (sections and columns)** on 2026-12-15 ("i like B ... we need to redesign the layout of each card as well ... show all for when table is too long ... charts need to be more usable ... be able to remove specific parts of a card"). Mocks: `dashboard-cards-redesign-mocks/index.html`. Build order below; nothing is built yet.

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

Acceptance per phase: unit tests, `npm test`, `npm run build`, and a real-browser check (`test:visual` or a Playwright screenshot) because happy-dom does no layout.

## Remaining Work
**Handoff (2026-12-15).** Branch `dashboard-cards-redesign` (pushed; PR open, merge when the owner is happy; it carries the sign-in reload fix and the rebuilt `frontend_dist/index.html`). Checks run: `npm test` (4538), `npm run build`, `vue-tsc`, `eslint`, the whole visual suite (637 passed) with a local Chromium config, harness check, `go build`. Not run: `go test`, the complexity tool (no backend code changed); not tried on the owner's own dashboard. **The alignment problem is not solved by P1 to P3**: the holes and ragged edges are the layout, which is P4. First file to open for P4: `frontend/src/components/dashboard/DashboardGrid.vue`, then `backend/internal/core/dashboard/dashboard.go` (the stored layout and its validation) and ADR-0065.
- **P4 - Sections** (stored layout schema, validation in `dashboard.go`, migration of old boards to one section, drag between columns and sections, new ADR amending ADR-0065, pitfall 75). Needs the owner's go once P1 to P3 are seen on the real dashboard.
- P1 to P3 are built (SPEC-003 2.129). Not done: the charts have no table view beyond the aria label and the arrow-key readout; a per-piece `order`/`span` field was left out (the fixed reading order was enough). Checked in a real browser with invented data in the shape of the owner's Weather and Fuel panels, not on the owner's own dashboard.
- Traps found: the visual specs need an installed Chrome (`channel: 'chrome'`); here a local config pointing at the cached Chromium was used and deleted.
