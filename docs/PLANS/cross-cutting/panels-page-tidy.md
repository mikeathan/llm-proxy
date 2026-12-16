---
status: active
date: 2026-12-16
last_reviewed: 2026-12-16
related_specs: [SPEC-003]
constitution_references: [V.2]
related_plans: [panels-redesign-and-read-explorer.md, garmin-and-service-presets.md]
evidence: Owner, 2026-12-16, after #461 was deployed, with three screenshots of Agents · Tools · Panels - "the panel list needs sorting out. too many things there it looks bad ... at the bottom it has existing panels. if we had loads it would look terrible ... maybe we need categories ... how am I meant to add a few garmin reads in a single panel. there is no way or it's not obvious", then "go ahead" on the four proposals below. Code read the same day - AgentPanels.vue, usePanelsPage.ts, domain/panelBuilder.ts offersOf, PanelSummaryCard.vue, PanelBuilder.vue, usePanelBuilder.ts, BuilderPieceRow.vue, stacks/agents/panels/panels.go resolve.
---

# Panels page: tidy the list, scale "Your panels", categories, several reads in one panel

**Status:** active; T1 to T4 built 2026-12-16 in the working tree of `main`, not committed (git waits on the owner). As built: SPEC-003 2.134. The static mock was removed once built, at the owner's word (2026-12-16). Frontend only; no route or contract changes.

## Why (what the owner hit)

1. **"Ready to add" is a flood.** `offersOf` (`frontend/src/domain/panelBuilder.ts`) made one card per ready-made panel **and one card per read
   with nothing picked**. With jellyfin, portainer, hollyar and garmin that was about 35 cards, 30 of them the same "Nothing picked yet" text,
   all above the owner's own panels.
2. **"Your panels" does not scale.** Each saved panel is a full card with its live reading (`PanelSummaryCard`); twenty panels is a long page.
3. **No categories.** Sources carry a category (`SOURCE_CATEGORIES`, `categoryOf` in `domain/sources.ts`; the Sources page groups by it since
   #460) but the Panels page ignores it.
4. **Several reads in one panel works but is hidden.** Each piece keeps its own tool and `read`, and the server reads each distinct
   tool+arguments once per refresh (`stacks/agents/panels/panels.go` `resolve`). But the builder's Read dropdown silently drops the open
   answer, every entry point was one read, the title was set from the first read, and a piece row did not say which read it came from.

## Design (accepted by the owner, 2026-12-16)

- **T1. Builder: a list of reads.** The Read dropdown and *Read it* become a list of the open source's reads; each row shows its name, its
  `about` and how many pieces of the panel come from it. Clicking a read reads it at once. A line says a panel can hold values from several
  reads and sources, up to 8. Each piece row names its origin (`garmin · sleep`). The title follows the pieces while the owner has not typed
  one: one read → `garmin today`, several reads of one source → `garmin`.
- **T2. Start from a source.** One row per enabled source, never one card per read: its name, category, how many reads, its ready-made panels
  as small *+ title* buttons, and *Build a panel →* (the builder on that source). The section sits below the owner's panels and is folded once
  there is a panel.
- **T3. Your panels as a list.** First on the page, as compact rows: health, title, what it reads, how often, on Home, Edit, ⋯; *Preview* opens
  its reading under the row. A List / Cards switch keeps the old cards; the choice is kept in the browser.
- **T4. Categories and search.** Chips *All* plus each category that has a source or a panel, and a search box; both filter the panels
  (by the categories of the sources they read; a tool that is not a source is *Other*) and the source rows.

Out of scope: drag to reorder pieces, more than 8 pieces, a category on an MCP tool.

## Remaining work

- [x] T1 builder read list · [x] T2 source rows · [x] T3 panel list · [x] T4 chips and search · [x] SPEC-003 2.134, learnings line, visual spec
- [x] Polish pass for a quiet phone layout (owner, 2026-12-16: "clean good ux and works nicely on mobile with not a lot of noise"): a row's
  title opens its preview (chevron), health is a dot with words only for *last good reading* or *failing*, Put on Home moved into ⋯, on a phone
  what it reads wraps under the title; chips scroll sideways; List / Cards sits beside *Your panels*; source rows put Build a panel beside the
  name and the ready panels under it; the builder has one hint, marks a read only once it is read, and hides the asked address on a phone.
- [ ] Owner review on vertex after deploy; then harvest this plan into the ARCHIVE.
