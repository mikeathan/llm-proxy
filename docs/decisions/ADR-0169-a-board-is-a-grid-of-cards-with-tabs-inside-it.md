---
id: ADR-0169
title: A board is a grid of cards, each with its own place and size, with tabs inside it
status: accepted
date: 2026-12-23
subsystems: [admin-ui]
supersedes: ADR-0144
superseded_by:
---

# ADR-0169: A board is a grid of cards, each with its own place and size, with tabs inside it

## Context
On a board of sections of columns (ADR-0144) the column set a card's width and the owner could only step its height. The owner (2026-12-23): "each card should be able to scale in and out; currently only scales in
height and don't look good", keep changing the layout "as we do now, just improve", and "maybe we need tabs inside dashboards … so we can have categories and not everything is shoved in one view", clean, and
working on a desktop and a phone. The grid before ADR-0144 let each card have a width, but left holes and ragged edges, so freedom of size had to come without those.

## Decision
We will make a board **one grid of twelve columns per tab**. A card stores its column (`x`), its width (`cols`, 2 to 12), its height (`h`, 2 to 24 rows; none fits its content) and, optionally, whether it is half or
full width on a phone or tablet (`narrow`). Its place down the page is not stored: cards are laid in list order, each as high as the cards above it in its columns allow. So nothing overlaps, and a card that is
removed or made smaller leaves no hole under it. A card that fits its content also takes up a gap of up to 160 px below it, so neighbours end level.

**Sections are the board's tabs.** *All* shows them one under the other; the tab open is remembered per board in the browser. The strip shows once a board has two tabs. *Add tab* is in the edit bar
beside *Add card* (amended 2026-12-23, SPEC-003 2.153: on its own under the bar the owner took it for a mistake).

The board's own measured width picks the grid: twelve columns from 860 px, two tracks below it. There a card is half or full width, and its height always fits its content.

**Every edit has a pointer and a keyboard path.** Drag the grip to move (the other cards make room as it goes, a dashed place shows where it lands, a tab under it takes it) or use the arrow keys on it; − and + scale a
card in steps, its height with it; the bottom right corner drags to any size, or takes the arrow keys. A ⋯ menu holds what is done less often. The edit bar keeps its layouts, which apply to the open tab, and gains
*Tidy up* and *Undo*.

**Old boards are converted when read and saved with the first edit.** A titled section and the untitled ones under it become one tab; a column becomes a place and a width; Compact becomes a height of 4 rows; Tall
and Extra tall, which were only least heights, fit the content. A grid board is marked `grid` and still stores each tab as a section of one column, so an older version can read it after a rollback.

## Consequences
- What a card shows grows with it: a number, a chart, a picture and a long list use the room the card has.
- Card heights are measured again (a `ResizeObserver` per card), which ADR-0144 had ended. It is safe because what is measured is the content's natural height, never the height the grid gave (pitfall 75).
- The server checks a card's place and size, not that cards do not overlap: they cannot, as the vertical place is computed.
- ADR-0065 is amended: a height the owner gives is now exact, and the content scrolls when it is larger. The order stored is still the order seen.

## Alternatives considered
- **Storing `y` as well** — holes and overlaps to resolve on every edit and every new card, and a second truth beside the order.
- **A grid library** — a heavy dependency for about 300 lines of pure functions, and none that fits a card to its content.
- **More boards instead of tabs** — the owner asked for categories inside Home; *All* also keeps the single view for those who want it.

## Links
- SPEC-003 2.152; `frontend/src/domain/dashboardGrid.ts`; `backend/internal/core/dashboard/dashboard.go`; `docs/architecture/pitfalls.md` 75.
