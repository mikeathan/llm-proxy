---
status: partial
date: 2026-12-18
last_reviewed: 2026-12-18
related_specs: [SPEC-003, SPEC-008]
constitution_references: [I.5, III.6, V.2]
related_plans: [feature-builder-plugins.md, feature-builder-examples.md, panels-rung1-threshold-alerts.md]
evidence: Read 2026-12-18 - ADR-0144, ADR-0097, ADR-0150, stacks/agents/panels_routes.go (propose_panel, lines 318-440), frontend/src/composables/panels/usePanelDraftActions.ts, backend/models/dashboard.go, backend/internal/core/dashboard/dashboard.go. Nothing run live.
---

# Rung 2 task plan: a whole board drafted in chat

Owner decision R4 (2026-12-17): rungs 1 and 2 may start, each with its own task plan first. This is rung 2's.

## Search first (the rung 1 lesson)

Searched `backend/`, `stacks/`, `frontend/src` and `docs/` for `propose_board`, `board_draft` and `BoardDraft`: **nothing exists**. What exists and is reused:

- Panels are saved by the Agents stack (`PanelsService.add`), a board is a **separate store**, the dashboard layout (`DashboardService.save`, `PUT /admin/api/dashboard`). A card holds only `panelCardId(panel.id)`.
- `usePanelDraftActions.placeOnHome` already does "save a panel, then add its card" as a client sequence. A board is the same sequence with N panels and one new board.
- A stack cannot import `core/dashboard` (ADR-0032), so one server operation across both stores does not exist and would need a new port. Rejected for v1 (below).

## Design

**`propose_board`** (Agents stack, dynamic tool beside `propose_panel`): `{title, sections: [{title?, panels: [<panel>]}]}`. A section's panels are its columns, equal widths. Limits: at most 4 sections, 3 panels in a section, 6 panels in all, no buttons (`actions`) in a board's panels (smaller schema, and a button is a separate decision per panel). The panel is the **same schema string** as `propose_panel`'s item (one constant, not a copy), so the two cannot drift.

- It checks and dry-runs **every** panel with the same code `propose_panel` uses (`panelProblem`, `dryRun`, panels-only refusal), writes nothing, and answers a `board_draft` tool card. Ids are made free against the saved panels and against each other.
- Cost: measured in the test and held under `MaxDynamicToolSchema` (16 KiB); the description is kept short. Dynamic tools are dropped on an 8192-token window, so the local model needs a window of at least 16k (**not measured**; stated in the handoff).

**Saving (client, owner only).** The card's "Add board" saves each panel (`PanelsService.add`, the same save a single panel uses: a step-up route, owner decision P7, so the first Add board asks for the passphrase and it then holds for a while), then one layout save that adds a board with the sections, columns and cards. Panels first: a panel with no card is harmless (it shows under Panels and "Add card"), a card with no panel is not.

- **Partial failure is honest, not rolled back.** The card names what saved ("2 of 4 panels saved") and keeps a retry that skips what is saved. Rejected: a server-side all-or-nothing across both stores (needs a new SDK port and a core write path for a rarely hit case).
- **The layout write replaces the whole layout** (`dashboard.Manager.Put`, no version check). The board add reads the layout at press time and writes straight after, as `placeOnHome` already does; a second tab editing in that gap is overwritten. Inherited, recorded as a pitfall in the learnings, not fixed here.
- **A retry after a reload.** The server refuses a panel id that is saved (409), so before saving the card lists the saved panels and takes one with the same id, title and pieces as already saved; otherwise a half-saved board could never finish.
- **Time.** Each panel's dry run may take 45 s (`resolveTimeout`); a board runs them three at a time under one 90 s deadline (the core's tool timeout is 2 minutes), and one refusal lists every panel that failed. A board that would pass the 24 saved panels the server allows is refused at draft time.
- **Board count:** `MaxBoards` is 20. The card reads the layout at press time and says "You already have 20 boards" before saving any panel.

## UI (no new visual language)

`BoardDraftCard.vue`, shaped like `PanelDraftCard`/`WatchDraftCard`: the label "Board draft · not saved yet", the title, then a compact outline of the sections and columns (the panel titles, as text, never HTML), a plain line "Adds N panels and a board; nothing is saved until you add it", one primary "Add board", one ghost "Not now". After: "Added" with "Open the board". A failure is inline and says what saved.

## Phases (each its own commit, full gate)

Status 2026-12-18: R2a, R2b and R2c are built (commits `c4bf74b3`, `4afbf0fb`, `e4f73000`); live check with the local model not run.

- **R2a** `propose_board` tool + tests (checks, refusals, size, ids). Capability line and `droppedOnSmallWindow`, examples file rows, `network-capabilities.md` row.
- **R2b** frontend: parse the card (`useBoardDrafts`), `addBoard` in `domain/dashboard.ts`, the sequence in a composable, `BoardDraftCard`, wired in `AssistantChat`.
- **R2c** docs: ADR amendment (proposed; ADR-0097: a board draft), SPEC clauses, learnings, harvest.

## Acceptance

`feature-builder-examples.md` rows that ask for several panels on one page become NOW. A fake-driven test per refusal; the live run with the local model is **not run** (no eval window; the owner declined).
