---
status: active
date: 2026-12-16
last_reviewed: 2026-12-16
related_specs: [SPEC-003]
constitution_references: []
related_plans: [dashboard-cards-redesign.md, panels-page-tidy.md]
evidence: Owner, 2026-12-16, after #462 was deployed, with three screenshots (the Edit card dock on the dashboard, the Panels list, the builder) - "allow the edit to be triggered in a card as well as global edit … add a nice edit icon next to the card … remove the navigational arrow and instead when user clicks the header navigates them there … get rid of this horrible edit panel mess … some buttons to make it smaller or bigger, the positioning can happen by dragging it only, and the delete as well … in the global edit … icons that explain the orientation … spacing increased and decreased"; "click the 3 dots … the panel doesn't show or is halved in list view"; "when we click edit … the source should auto select in the drop down"; "is there a better way to display the retrieved reads".
---

# Dashboard: a card is edited in its own header; the Panels list and builder fixes

**Status:** active; built 2026-12-16 in the working tree of `main`, not committed (git waits on the owner). As built: SPEC-003 2.135, ADR-0144 amended.

## What was built

- **D1. Card header.** Title is the link to the control page (Panel `title` slot); ↗ removed; source chip (hidden below `sm`) and a pencil.
- **D2. Edit in the header.** One card from its pencil, or every card in board Edit: grip (drag, or arrow keys), − / + height, Pin to Home,
  remove with Undo, Done (one card). Dock (`DashboardCardInspector`) and Move picker (`DashboardMovePicker`) deleted.
- **D3. Edit bar.** Columns icons for every section at once (keep heights), As shipped, Spacing tight/normal/roomy (`spacing` on the board,
  validated in `backend/internal/core/dashboard`), a hint line. Old `PRESET_*` / `applyPreset` / `presetOf` replaced by `arrangeColumns`,
  `resetToShipped`, `arrangementOf`, `setSpacing` (`frontend/src/domain/dashboard.ts`).
- **P1.** Panels list no longer clips the row ⋯ menu; the folded source list has a chevron.
- **P2.** Builder opens a saved panel on its first piece's source and read, and reads it.
- **P3.** Read explorer: keys first, tables by default, item previews, plain values, hover-only *+ pick* (`previewOf`, `plainText`).

## Checks run

`npm test` (507 files, 4675 tests), `npm run build`, `npm run test:visual` (658 passed; `dashboard-network.png` baseline updated),
`go test ./...`, `go run ./tools/check-complexity/`.

**Height steps (owner chose four, 2026-12-16):** Compact (-1, body capped at 12 rem, scrolls), Normal (1), Tall (2), Extra tall (3).
`allowedRows` in `core/dashboard`, `ROWS_OPTIONS`, the frame steps by list position; SPEC 2.135 and ADR-0065 amended. Checks run after
this slice: `npm test` (4676 pass), `npm run build`, full Playwright (658 pass), `go test ./...`, check-complexity.

## Remaining work

1. **Owner review** of the new header and edit bar on the deployed build, desktop and phone.
2. Commit / PR when the owner says so (include `backend/internal/transport/http/frontend_dist/index.html` from the build).

**Start here:** `frontend/src/components/dashboard/DashboardCardFrame.vue` (the header) and `DashboardGrid.vue` (`solo`, `gripKey`).
**Traps:** see `docs/learnings/admin-ui.md`, the 2026-12-16 entries on the card edit in the header and the Panels page.
