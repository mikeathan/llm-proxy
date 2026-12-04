---
status: partial
date: 2026-12-04
last_reviewed: 2026-12-04
related_specs: [SPEC-008, SPEC-003]
constitution_references: [I.1, I.2, I.3, I.5, III.2, IV.6]
related_plans: [agent-housekeeping.md]
evidence: Owner, 2026-12-04: the Housekeeping screen (watch form, Undo, long sources editor) was "not good"; asked for Watch on the item, Undo on the item, and a grouped sources editor. Advisor reviewed both designs.
---

# Agent housekeeping UX: handoff (v0.168.0)

**Branch:** `agents-sources-watch-undo-redesign`, from main at v0.167.0 (#370). Not committed or pushed. Four deletions were staged by a `git rm`
(AgentHousekeeping.vue, SourceForm.vue, useAgentHousekeeping.ts and its test); the rest is unstaged. Merge order: none.

## Built
- Backend (`stacks/agents`): a watch's `field` is the picked value's path (`fieldByPath`; the shipped form sent the path while the stack compared labels,
  so saves failed); undo takes `{at, kind, name}` and works only on the latest change of an item (`undoableEntry`, `latestOfItem`); list marks `undoable` per item.
- Frontend: toast with an action (`undoable`, 10 s, paused on hover/focus); `useUndoOffer.around`; shared stores for changes, watches, idle and sources;
  Watch started from a card's Settings and shown on the face as "Watching · …" (`PieceWatch`, `watchTarget`); Recently removed rows; idle note on items; deleting a dashboard card puts the card
  back where it was on Undo (`spotsOf`/`putBack`); Agents · Tools split into MCP servers / HTTP sources / Panels (`?section=`, `?source=`); sources as
  `SourceRail` + `SourceDetail` (Connection folded, reads as names, one open, save row only when changed, unsaved-change guard).
- Removed: the Housekeeping panel, the watch form on Agents · Tools, the Recent changes list, `SourceForm.vue`.

Added after review: time and size watches (the line is typed in seconds/minutes/hours/days or MB/GB/TB and converted with the stack's 1000-based factors, `domain/units.ts`); a new source opens with no read, and Save names what is missing (`domain/sourceChecks.ts`, red border, "Still needed: …").

## Checks run
`go test` in `stacks/agents` and `backend`, `check-complexity` (OK), `npm run build`, `npm test` (443 files), the two Playwright specs for Agents · Tools and
sources/panels. **Not run:** the full `npm run test:visual`, anything on vertex.

## Left, in order
1. Owner: look at the new screens (list and detail, Watch this, Undo notice) and say what to change. Needs: a look on the dashboard with a panel of a plain count (Pi-hole blocked, film count); Watch starts in the card's Settings.
2. Owner: on vertex, watch a number on a card, cross the line and see one message; delete a panel and Undo (card returns); remove a source with a key and Restore (asks for the key).
3. Ask for a watch in chat ("tell me when films go over 500"): a draft card like `draft_setup`, a new assistant tool and prompt change. Not built; needs the owner's yes.
4. Watching an MCP tool's number needs a scheduled MCP call: new scheduled work, an owner decision. Not built.
5. Panels list still does not show a panel's watched numbers; the card and the source's page do.

## Traps
- `useToast` is module state; tests that mock it must include `undoable`.
- Undo of a dashboard delete restores the panel via the server and the card via the dashboard's saved layout; restoring later from Recently removed brings the panel but not the card (use Put on Home).

## Start with
`frontend/src/components/agents/AgentSources.vue` and `frontend/src/composables/agents/useUndoOffer.ts`.
