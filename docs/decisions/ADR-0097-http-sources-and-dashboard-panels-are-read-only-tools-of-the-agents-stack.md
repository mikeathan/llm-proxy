---
id: ADR-0097
title: HTTP sources and dashboard panels are read-only tools of the Agents stack
status: proposed
date: 2026-12-02
subsystems: [mcp, admin-ui]
supersedes:
superseded_by:
---

# ADR-0097: HTTP sources and dashboard panels are read-only tools of the Agents stack

## Context
The owner wants to ask the assistant about things on their own network (Nodeherder's MCP server, a Pi-hole, Home Assistant) and keep the answers
on the dashboard. Nodeherder's one MCP tool needed names (devices, metrics) that its server publishes only as a text resource, which the MCP client
did not read. Plan: [sources-and-panels.md](../PLANS/cross-cutting/sources-and-panels.md); owner decisions P1-P7 there.

## Decision
We will keep three read-only pieces in the Agents stack (`stacks/agents`), all through the guarded HTTP client:

- **MCP guide.** The client reads a server's text resources (at most 8, 32 KB) and offers them as `mcp_guide__<server>`, which never asks; each
  server tool's description points at it. Resources are read, never subscribed to or written.
- **HTTP sources.** The owner saves an address, a sign-in (none, bearer or one named header, sealed like an MCP key; a key in the query is
  refused) and optional value paths. Each becomes a tool `source__<name>`: the model cannot change the address or the request.
  One GET, 15 s, 1 MiB, shared for 30 s. *Amended by ADR-0098: a source is a service with named reads, and the tool's one argument picks a read.*
- **Panels.** A panel is a list of pieces (number, status, text, list, table, line chart), each one call of an offered MCP tool or source with
  fixed arguments and a value path. The assistant proposes one with `propose_panel`, which only checks it; the chat shows the checked panel as a
  card (a new generic `tool_card` event, attended web chats only) and the owner previews or adds it with the passphrase. A saved panel's card reads
  while on screen, at most every 30 s, through one shared server-side view. Panels have no buttons that act (P1).

Saving, testing or previewing a source or a panel is a step-up action (Constitution I.5).

## Consequences
- The owner can add a useful card by asking, without a new stack or new code per device.
- Text from an MCP guide or a source is the device's own text and may name devices. ADR-0096 (device names never reach a model) covers only the
  core's network inventory; this text reaches the model as tool output and is treated as untrusted (V.2).
- A saved panel calls its tools without asking, so a panel may read only tools that never ask: HTTP sources and tools of MCP servers set to
  Allow. A tool of a server that asks first is refused with the way to allow it (`panelProblem`), and a saved panel stops reading it if the
  server is set back to Ask. The draft card and the Agents list show each call's exact arguments, so the owner sees what they approve.
  **Recommended, not yet confirmed by the owner (2026-12-02):** an Ask server's tools stay off panels; a read-only server is set to Allow
  (the owner set Nodeherder to Allow). A per-tool "panels may use this" switch would come only if a server that mixes reads and writes needs it.
- Lock down is the core's switch; the stacks cannot see it. The Agents stack's dial refuses while it is on (`refuseWhileLockedDown`), so no
  MCP server, source, panel refresh or preview is reached during lock down.
- Dynamic tools are in the "general" category, so a local model on a window under 16k tokens is not offered them (as MCP tools already were).
- No stack-to-stack call: a panel cannot show the Network or Radio stack's data (P2).

## Alternatives considered
- **A Nodeherder stack** — one stack per device does not scale; MCP plus sources covers it.
- **The model writes the request (URL, headers)** — refused: a prompt-injected model could reach any address with the owner's key.
- **Model-written HTML or charts on the card** — refused: cards draw only typed pieces as text.

## Amendment 2026-12-05 (v0.176.0): a card adapts to its data in fixed code
A card now draws a reading according to its shape and unit: grouped numbers, a thin meter for a percent, bars for a list of plain numbers, right-aligned number columns, a chart's last, low and high, an ISO time as how long ago, long text folded. It is fixed client code (`domain/panels.ts`) using CSS widths only: still typed pieces as text, no model-written markup. The six kinds and `propose_panel`'s schema did not change, so a draft costs no more, and no runtime skill was added (the model designs nothing of the look). A new kind (a gauge) or a field would change P4 and the schema size and needs a decision.

## Amendment 2026-12-18 (proposed): a board of panels can be drafted in one card

`propose_board` (Agents stack, beside `propose_panel`) drafts a dashboard board: 1 to 4 sections, each 1 to 3 panels side by side (ADR-0144), at most 6 panels in all, no buttons (`actions`). Each panel is `propose_panel`'s own title, refresh and pieces (its schema text is taken from `propose_panel`'s, so the two cannot drift) and goes through the same checks: the tools a panel may read, a source kept for panels only refused, and a dry run of every piece. The tool writes nothing and answers a `board_draft` card. About 1.9 KB of schema and 0.4 KB of description on every request, offered when `propose_panel` is.

The owner adds the board from the card: each panel is saved (the same save a single panel uses), then one layout save adds the board. Panels go first, because a panel with no card is harmless and a card with no panel is not. **There is no rollback across the two stores**: a failure says how many panels are saved, and pressing Add again skips the ones already saved (same id, title and pieces, so it also works after a reload; the server refuses a taken id and never renames). The draft's dry runs go three at a time under one 90 s deadline and one refusal lists every panel that failed, and a board that would pass the 24 saveable panels is refused when drafted. The board limit (20) is checked before anything is saved. The layout save replaces the whole layout with no version check, as every layout write does today; a second tab editing in the gap is overwritten (recorded in `docs/learnings/automation.md`). **Rejected:** one server operation across both stores, which needs a new SDK port and a core write path for a rarely hit failure; and a board that references panels by id, because a draft's panels are not saved yet. Comes into force when the owner merges.

## Amendment 2026-12-22 (proposed): lists to pick from
A panel may carry `choices`, lists whose values are all approved at the save: ADR-0162.

## Links
- Plan: [sources-and-panels.md](../PLANS/cross-cutting/sources-and-panels.md) · SPEC-008 2.1 · SPEC-003 2.101 · ADR-0069 (MCP in the Agents stack) · ADR-0098 (sources are services with reads).
