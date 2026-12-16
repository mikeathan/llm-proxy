---
status: active
date: 2026-12-16
last_reviewed: 2026-12-16
related_specs: [SPEC-003, SPEC-008]
constitution_references: [I.2, II.15, III.6, V.2]
related_plans: [garmin-and-service-presets.md, sources-and-panels.md, panel-actions-and-service-discovery.md, dashboard-cards-redesign.md]
evidence: Owner, 2026-12-16, after #460 was deployed - "how do I create a Garmin panel? am in the http source for Garmin that I added and can't find any button for that ... also the panels page needs a complete redisgn", then "yes and make the exploration of the http reads easier. include all that in new plan for work". Code read the same day - frontend AgentPanels.vue, SourceDetail.vue, SourceReads.vue, SourceReadEditor.vue, SourceTestResult.vue, AnswerTree.vue, panelsService.ts; backend stacks/agents templates.go (offersFor, readPanelsFor), panels_routes.go (GET/POST/PUT/DELETE, /preview), panels/panels.go (Piece, Kinds, MaxPieces 8), sources/sources.go (Reading, Value), sources_routes.go (testAnswer, maxTree 64 KiB), tools.go (stackCaller). Live, read-only GET /admin/api/sources on vertex - the garmin source has 9 reads with 0 picked values, no templates, and every/panels_only empty.
---

# Panels: a page that makes panels, and reads that are easy to explore

**Status:** active. The owner accepted Q1 to Q4 as proposed on 2026-12-16 ("do your recommendations"), recorded in
[ADR-0147](../../decisions/ADR-0147-a-dashboard-card-reads-a-sources-whole-answer-and-panels-are-made-on-the-panels-page.md). P1 to P5 were built
the same day in the working tree of `main`, not committed (git waits on the owner). As built: SPEC-008 2.23, SPEC-003 2.133.
- Design mock: [panels-redesign-and-read-explorer-mocks/index.html](panels-redesign-and-read-explorer-mocks/index.html).
- Builds on ADR-0097 (sources and panels), ADR-0098 (a source is a service with named reads), ADR-0113 (usual panels, last good reading),
  ADR-0146 (presets, panels-only sources) and ADR-0144 (sections of columns on Home).

### As built, where it differs from the design below
- The builder is `?section=panels&panel=new|<id>` (and `source`, `read`) on Agents · Tools, not a separate path (ADR-0147 point 2).
- B2 *Test all* is a loop in the frontend (`useHttpSources.testAllForm`), one read after another; the route itself is unchanged apart from
  `asked` and `size`. The test route never uses the floor (it never reads what is kept), as before.
- The builder explores HTTP sources only. An MCP tool has no route that hands the screen its raw answer.
- F1's breadcrumb was left out: a search hit shows its whole path, and the tree shows where a value is.
- A chart's axis column was found to have no width (labels hung outside the card); fixed in `PanelChart.vue`.

## Why (what the owner hit)

1. **There is no way to make a panel on the Panels page.** `AgentPanels.vue` only lists saved panels, with *Put on Home* and *Remove*. Its
   intro says panels are made by asking the assistant. A panels-only source (Garmin, ADR-0146) never reaches the chat, so that path is shut.
2. **The one other way is hidden.** *Add a panel: garmin today* (`SourceDetail.vue:116`) shows only when a read already has picked values
   **and** the form has no unsaved change. The Garmin preset ships nine reads with no values, so a new Garmin source offers nothing, and
   nothing says why.
3. **The list shows machine text.** Each row prints the tool name and its JSON arguments (`source__garmin {"read":"today"}`), not the
   values the panel shows. There is no preview, no edit, no health.
4. **Exploring a read is slow.** One read is tested at a time inside a form of name, path and method. The answer is a nested tree:
   - no search;
   - lists cut at 20 items with no way to see the rest;
   - no table for a list of objects (Garmin `week`, `activities`);
   - no mark on a value already picked, and no unpick from the tree;
   - an answer over 64 KiB (`maxTree`) is shown only as text, so nothing can be picked from it;
   - the date places are filled in on the server, and the screen never shows the address really asked;
   - a picked value gets its raw key as its label (`totalSteps`), and its unit must be typed.
5. **A panel piece addresses a picked value by its position** (`values[2].value`, `templates.go:89` and `:112`). Remove or reorder a read's
   values and every panel on that read shows the wrong number, silently: saving a source (`sourcesChange`) does not touch the panels that
   read it (checked by reading the code 2026-12-16; not yet shown by a test, P3 adds one).

## Goals

- From the Panels page, the owner can make a panel from **any** source or allowed MCP tool, panels-only included, without a chat.
- The owner sees each panel as it looks on Home, can edit it, and can tell at a glance if it is failing.
- Exploring a read is fast: test all reads at once, search the answer, see lists as tables, pick and unpick in place.
- Picking a value for a panel does not require changing the source.

Out of scope: new piece kinds, a new card kind, the curated Garmin panels (they stay in `garmin-and-service-presets.md` Remaining Work 2
and will use the builder once it exists), MCP servers' own setup screens.

## Design

### B1. A panel piece can read the answer itself (backend, needs an ADR)

Today a source piece can only point into the read's **picked values**, by index. Proposed:

- When a panel calls a source read (`stackCaller.Call`, no chat limit), the tool text also carries `answer`, the decoded body the read
  already keeps (`Reading.Body`), bounded by the read's existing 1 MiB cap. A piece's `path` can then point straight into it:
  `answer[0].totalSteps`, `answer.sleepScores.overall.value`, with the same closed path grammar (`domain/sources.ts` `childPath`).
- Picked values (`values[...]`) keep working, so saved panels and the chat do not change.
- The chat **never** gets `answer` when a read names fields (unchanged; II.15, ADR-0122). A panels-only source still reaches no model.
- **Key it on an explicit panel-draw marker, not on "no limit".** Two paths call a source with limit 0 today: `stackCaller.Call`
  (`tools.go:276`) for drawing a card, **and** `dryRun` (`panels_routes.go:427`), which checks the assistant's `propose_panel` draft and
  sends the model each failing piece's answer excerpt and its similar paths (`panels_routes.go:438-443`, SPEC-008 2.10). If `answer` were
  added whenever the limit is 0, a dry run would hand the model the whole body of a source whose fields were meant to keep it out. So:
  the owner's card draw and the builder's preview (`/panels/preview`, owner only) set the marker; `dryRun` never does, and its excerpt and
  similar paths stay built from the values as today. A Go test checks a dry run of a piece with an `answer...` path shows the model no
  body text.
- New pieces made in the builder use `answer...` paths, so removing a value from a read cannot shift a panel.

Why not keep the current way (save the picked value on the read first, then point at its index)? It ties every panel to the read's field
list, makes each panel a source change (passphrase, form save), and keeps the index trap of item 5. The answer is already in memory; this
only lets a panel's path reach it.

Verified 2026-12-16: a panel decodes the tool's text and applies each piece's `path` to it (`panels/panels.go:518`, `decode(res.Text)`), so
B1 is a change to what the source tool writes for a panel call, not to the panel resolver. Still to check when building: what a piece keeps
per reading (`maxGood`, `MaxTableRows`, `MaxPoints`) still bounds what is stored.

Alternative if the owner prefers no backend change: the builder saves picks onto the read (as today) and the panel stores the value's
*label*, with a resolve-time lookup by label. Smaller change, keeps the source edit and passphrase in the flow.

### B2. Test all reads (backend, small)

`POST /sources/test` takes one read today. Add `reads: ["*"]` (or a loop in the frontend, if the floor allows it): each read returns
`ok`, its problem, the **address asked** with date places filled (`{date:-6}` becomes `2026-12-10`), the answer's size, and whether it can
be drawn as a tree. The source's `every` floor still applies per read (ADR-0146); a read inside its floor answers from the last reading and
says so.

### F1. The read explorer (frontend, shared by the source page and the panel builder)

One component, `ReadExplorer.vue`, replaces the answer area of `SourceTestResult.vue`. It reads one test answer.

- **Search** keys and values (`steps` finds `totalSteps`, `dailyStepGoal`), with matches opened and marked.
- **Breadcrumb** of the path under the pointer; click a crumb to fold back to it.
- **Lists of objects as a table**: columns are the keys found in the first items (bounded), rows paged 20 at a time, never cut silently.
  A column header offers *Pick the latest*, *Pick the first* or *Chart this column* (a chart piece with `x` from a date-like column).
- **Picked marks**: a picked value shows a check and its label; click again to unpick.
- **Suggested label and unit**: `totalSteps` → "Total steps"; `sleepTimeSeconds` → "Sleep time", unit `s`; `distanceInMeters` → unit `m`
  (only units ADR-0109 already knows). The owner can change both; a suggestion is never saved without a visible field.
- **Big answers**: over 64 KiB the tree is still drawn lazily (folded, bounded by depth and items), not shown only as text. The server bound
  moves from "tree or text" to "tree up to the read's 1 MiB cap, sent once"; measure the browser cost before raising it.
- **Preview as on a card**: each picked value shows how the card would write it (durations, sizes, units).

### F2. The source page

- The read tabs become a **list of reads with status**: name, address, last test (ok, problem, size), picked count. *Test all* on top.
- Picking a read opens the explorer beside it (stacked on a phone). Name, path and method move under *Edit read*.
- The hidden panel block is replaced by one always-visible line: **Make a panel from this source →** that opens the builder with this
  source chosen. When the source is unsaved, it says "Save the source first" instead of disappearing.

### F3. The Panels page

Layout (mock section 1):
- Header: title, one line of intro, **New panel** (primary).
- **Ready to add**: the offers of every source (`templates` from `GET /sources`, the usual panels of ADR-0113 and the read panels), each a
  small live preview with *Add*. The server offers nothing for a read with no picked values (`readPanelsFor` skips it), so the frontend
  adds one quiet entry per such read ("garmin · today: no values picked yet"), linking to that read on the source page in P1 and to the
  builder from P5. Empty when there is nothing at all, with no placeholder text.
- **Your panels**: a grid of live cards drawn with the dashboard's own `PanelPieces.vue`, each with:
  - its sources as chips (`garmin · today`), its refresh, and a state: *ok*, *showing the last good reading since 14:02*, or *failing*
    with the reason and *Fix*;
  - *On Home* (or *Put on Home*), **Edit**, and an overflow menu with *Duplicate* and *Remove* (undo, as today);
  - the tool calls only under *Details*.
- *Recently removed* stays below (`RemovedItems.vue`).
- Phone: one column; the builder opens as a full screen.

### F4. The panel builder (new and edit)

A route `/agents/panels/new` and `/agents/panels/:id` (full page, not a sheet, so the explorer has room). Two columns (mock section 2):

- **Left, the data.** Pick a source (sources and Allow MCP tools, grouped by the source categories of #460), then a read, then the read
  explorer (F1). Clicking a value adds a **piece**. A column's *Chart this column* adds a chart piece; a whole list can be a list or table.
- **Right, the panel.** Title, refresh (*every*, not below the source's floor; *only when I press Refresh*), and the pieces:
  drag to reorder, change kind (number, status, text, list, table, chart), label, unit, *good* values for a status. A **live preview**
  through `POST /panels/preview` redraws after each change (debounced, at most one request in flight).
- **Save** (POST or PUT `/panels`) and a *Put on Home* switch that is on for a new panel. Up to 8 pieces (`panels.MaxPieces`).
- A panel may mix sources (Garmin steps beside the weather); each piece names its own tool, as today.

A chat-drafted panel opens in the same builder for edit.

## Phases

Each phase is one PR. The order lets the owner use a piece of it after each merge.

| Phase | What | Acceptance check |
|---|---|---|
| **P1** (built) | F3 list part: live cards, states, Details, Ready to add (offers from every source), *Make a panel from this source* line on the source page with the "save first" text. No builder yet: New panel links to the source list. | Vitest for the state words and offer list; visual spec of the page, empty and with 3 panels; the Garmin source with no picks shows the line, not nothing. |
| **P2** (built) | F1 read explorer in the source page: search, breadcrumb, table for lists, paging, picked marks, unpick, label/unit suggestions. | Vitest on the explorer with a Garmin-shaped answer fixture (a 7-day list); e2e picks a column's latest value. |
| **P3** (built) | B1 (after its ADR) + B2. | Go tests: dropping a read's first value shifts a `values[N]` piece today (the trap, then fixed for new pieces); a piece with `answer[0].x` resolves on a card draw; the chat text and a `propose_panel` dry run of a read with fields carry no `answer`; Test all fills date places and keeps the floor. |
| **P4** (built) | F2 source page reads list with status and Test all. | Vitest; visual spec of a source with 9 reads. |
| **P5** (built) | F4 builder, new and edit, live preview, mixed sources. | e2e: New panel → garmin → today → pick 3 values → Save → card on Home. Visual spec desktop and phone. |
| **P6** | Harvest: SPEC-003 and SPEC-008 as built, learnings, ADR accepted, the Garmin plan's step 4 rewritten to "New panel". | `./scripts/check-agent-harness.sh` passes. |

## Questions for the owner

Answered 2026-12-16, all four as proposed: B1 yes; the builder its own screen; the Panels page stays under Agents · Tools with a *New panel*
entry in Home's *Add card*; the per-read offers leave the source page. See ADR-0147.

## Risks and traps

- **The index trap** (Why, item 5) is live today. Until B1, do not reorder a read's values on a source that has panels.
- **Preview cost**: every builder edit calls the source. The preview must respect the source floor (answer from the last reading inside
  it) and never run a panel's actions (ADR-0099).
- **Big trees in the browser**: a 1 MiB answer as a DOM tree is slow. Draw folded and lazily; page lists; measure on the phone.
- **The home's 1280x720 fit** has broken three times (`learnings/admin-ui.md` 2026-12-12); an *Add card* entry must not add a line to it.
- **Copying answer fields in the composable**: `useHttpSources` copies only fields it knows (`learnings/mcp.md` 2026-12-15); new test
  answer fields (address asked, size) must be added there.

## Remaining Work
1. Owner: review the uncommitted change (`git status`), then approve a branch, commit and PR. Deploy.
2. On vertex: open the Garmin source, set "at most every 15 minutes" and switch the chat off again, save (the first save before #460 lost
   them). Then Panels → New panel → garmin → today → Read it, click the values, Save. This is also the Garmin plan's P0.
3. After that real Test: the curated Garmin panels (`garmin-and-service-presets.md` Remaining Work 2) can be ready panels made the same way.
4. Later, if wanted: explore an MCP tool's answer in the builder (needs a route that returns its raw answer to the owner's screen).
5. After merge and use, harvest (P6): archive this plan.
