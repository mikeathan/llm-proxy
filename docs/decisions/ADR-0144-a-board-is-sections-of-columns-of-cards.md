---
id: ADR-0144
title: A board is sections of columns of cards
status: superseded
date: 2026-12-15
subsystems: [admin-ui]
supersedes:
superseded_by: ADR-0169
---

# ADR-0144: A board is sections of columns of cards

## Context
The grid of ADR-0065 placed each card by its own width (3, 4, 6, 8 or 12 of 12) with sparse auto-placement and 4 px brick packing. A row never added up to twelve, so right edges were ragged, and a wide card could not go under a short one, so there were holes (owner screenshots of Garden, Weather, Cheapest fuel and Today, 2026-12-15). `dense` would fix the holes but breaks "the order stored is the order seen". The owner chose layout B (sections and columns) over a per-card width fix, and asked for drag to move.

## Decision
We will make a board **sections of columns of cards**. A section is a named (or untitled) row of 1 to 4 columns on the grid of twelve, each column at least 3 wide, the widths adding to 12. A column is a flex stack of cards, so there are no holes and no ragged edge. The stored board keeps `cards` as one flat list and adds `sections` (id, name, columns) and, on each card, `section` and `column`; the order in the list is the order inside a column. A card's own width (`cols`) is no longer a choice: the column sets it. Height stays 1x (natural) or 2x (a minimum), as in ADR-0065.

A board saved without sections is read from the old grid's own intent: a full-width card (12 of 12, such as the radar) is a section of one column, and a run of narrower cards is one section of two columns dealt out in saved order (a lone one is one column); past 8 sections the rest join the last. The sections are untitled, and are saved on the first edit; there is no server migration. The server validates the shape (at most 8 sections, unique ids, names up to 40 characters, widths as above, every card of a sectioned board in a real section and column) and refuses the rest. A card added, pinned or put back arrives without a place and goes to the shortest column of the first section: the screen does it before saving, and the server does it too for a writer that does not know the sections (a canvas pinned from the assistant appends a card to Home), so such a write is never refused.

Moving has a pointer path and a keyboard and phone path for everything: drag a card by its grip with pointer events (a mouse and a finger alike; the pointer's place among the cards' middles picks one insertion line, and nothing is drawn at rest), or use Move to, which opens a picker of the sections and columns drawn at their widths, and the earlier and later buttons; drag a column divider (snapping to whole grid columns, never under 3) or use the arrow keys on it; a section header in Edit is an editable title and one ⋯ menu (columns choice, move up or down, remove), with Add section at the end. Removing a section hands its cards to the section before it. Below the tablet width every column stacks full width.

A card's settings (Normal/Tall height, earlier and later, Move to, Pin to Home, Settings and source, Remove) are one "Edit card" button per card that opens a dock along the bottom of the window (`DashboardCardInspector.vue`, held by the grid as `inspecting`), on a phone and a wide screen alike. It sits outside the card so a long table or a full-width card stays in view and keeps its width while it is edited, and a card that moves and is built again does not close it. Tried and dropped: rows opened inside the card, and a side panel (it covers a full-width card). Also dropped, after the owner's first use: HTML5 drag and drop (it has no touch), permanent dashed "Drop a card here" boxes in every column, and a Move to dropdown that named a place only once chosen.

**Amended 2026-12-16 (owner: "lets get rid of this horrible edit panel mess … the positioning can happen by dragging it only"; SPEC-003 2.135).** The dock, the Move picker and the earlier and later buttons are gone. A card's actions are in its own header while it is edited (with the board, or on its own from a pencil beside its title): a grip, − and + for its height, Pin to Home, remove with Undo, and Done. Moving is still possible without a pointer: the grip is a button that takes the arrow keys (↑/↓ inside its column, ←/→ to the column before or after, across sections), so the keyboard path this ADR requires stays, with nothing drawn for it. The card's title is the link to its control page. The edit bar arranges every section at once with column icons, and a board has a spacing (tight, normal, roomy) stored with it.

**Amended 2026-12-16 (owner: column icons "stacked instead of nicely and adaptively aligning"; asked for layouts such as two side by side with one wide below; SPEC-003 2.137).** The edit bar arranges the whole board, not every section alike: each titled section, with the untitled ones under it, is one group, so an old board's one-card sections join instead of each being halved. A new column count deals the cards out evenly in reading order. Three layouts of rows (two then wide, wide then two, wide then three) are made of the sections this ADR already has. No new stored field: a layout of rows is only sections, so the server and the stored shape are unchanged. Rejected: storing a named template on the board, which would be a second source of truth beside the sections.

## Consequences
- Easier: a short card never leaves a hole, rows are always even, and the owner can group cards (a section is a heading). The layout presets become "the same columns in every section" (one column, two columns, compact: four).
- Harder: the layout has a second dimension to keep valid in both `domain/dashboardSections.ts` (the pure edits) and `backend/internal/core/dashboard/sections.go` (validation); the two must agree.
- ADR-0065 decisions 2 (sparse auto-placement, never `dense`) and the brick packing are replaced; its height rule, "the order is the order seen" (now section, then column, then position) and "a stack's cards follow the stack" stand. The `ResizeObserver` packing is gone.
- The `dashboard-network` mobile baseline is 17 px shorter (the desktop ones and `dashboard-home` are unchanged): the old packing rounded every card up to 4 px.

## Alternatives considered
- **Keep the 12-column grid and widen the last card of a row** - fixes ragged rows only for the case it is built for, and still leaves holes.
- **`grid-auto-flow: dense`** - fills holes but breaks "the order stored is the order seen" and makes a move change cards far away.
- **A free-form canvas (x, y, width, height per card)** - a phone has no free-form layout, and a moved card would overlap others.

## Links
- Plan: `docs/PLANS/cross-cutting/dashboard-cards-redesign.md` (P4); SPEC-003 2.130; pitfall 75.
- Code: `domain/dashboardSections.ts` (removed with ADR-0169), `frontend/src/components/dashboard/DashboardGrid.vue`, `backend/internal/core/dashboard/sections.go`.
- Real-browser proof: `frontend/e2e/dashboard-sections.visual.spec.ts`.
