---
id: ADR-0105
title: One check tool shows the assistant what the owner has saved and how it stands
status: proposed
date: 2026-12-03
subsystems: [mcp]
supersedes:
superseded_by:
---

# ADR-0105: One check tool shows the assistant what the owner has saved and how it stands

## Context
On vertex (2026-12-03) the owner asked the assistant to list their films. The saved `movies` read picked no values, so the answer was cut
(ADR-0102) and the assistant could only offer a fix in general words. The same day a saved panel showed "the answer has nothing at
`data[0].values[0].value`" every few hours (a one-hour window on a sensor that reports hourly). In both cases the assistant could draft the
fix (`propose_source`, `propose_panel` with `replaces`) but could not see that anything was wrong, or what the owner had saved: the services
report (ADR-0099) reaches the capability panel and the next-step chips, not the model. The owner asked for the assistant to know what
exists, and to offer a fix when asked, in a way that is generic and cheap (`docs/learnings/mcp.md`, 2026-12-03).

## Decision
We will add one read-only tool, `check_setup`, to the Agents stack, instead of a status tool for each kind of thing.
- With no arguments it lists every saved HTTP source, panel and MCP server with one status word: ok, degraded (a panel shows a kept
  reading), failing, needs_picks, too_big, values_missing, error, off, ready, not_read_yet. With `kind` and `name` it shows one item: what it
  reads, why it is not ok, and the tool that drafts the fix (`propose_panel` with `replaces`; `propose_source` with the same read name; none
  for a server, which the owner fixes in the UI).
- It makes no call. It reads what the stack already holds: the kept panel views, the readers' last outcome for each read (new:
  `sources.Reader.Note` and `States`; an outcome belongs to the read as saved, so an edit starts clean) and the connections' states. A
  panel is read only when asked for one panel with `fresh`.
- Its description is in the model's context every turn and names the saved items (kind and name), within the 1,024-byte bound, and no
  status. The core lists tools on every step of a run, so a status there would change the tool block mid-chat (a source call that sets
  needs_picks, a panel refresh) and break the model's prompt cache; the names change only when the owner saves or removes something, as
  `propose_panel`'s list does. Status comes from calling the tool. Text a tool or server wrote appears only in a detail answer, which says it
  is the tool's or server's own words.
- The flow: say what is wrong in one line and draft the exact fix. *Amended 2026-12-04 (ADR-0106):* it drafts at once; it no longer waits for a yes.
We will also keep a panel piece's last good reading when a refresh finds nothing at its path (`View.KeepReadings`, `kept`), so a gap is shown
as a gap. A failed call, or a tool no longer offered, is still a problem the owner sees. A panel always reads with no chat cap
(`stackCaller` passes limit 0), so a chat's cap on the context (`check_setup` with `fresh`, a draft's check) never shortens what the screens
share or is taken for a chat's own call.

## Consequences
- The assistant knows what exists without the core, the SDK or the prompt changing, and what needs a look by asking; the cost is a few
  hundred bytes of tool description when something is saved. The description names items and no status, so it is stable within a run.
- It starts only when the owner asks or mentions a problem. Nothing watches and speaks first; a "Fix <name>" chip on a degraded item is the
  next step, if the owner wants it.
- A server that fails has no fix tool; the answer says where to look.
- A panel's larger read allowance does not clear "needs picks": only a chat's own call that fits, or a saved edit, does.

## Alternatives considered
- **A status tool per kind.** More tools, and the model must know which to call.
- **The inventory in the base prompt (core and SDK change).** Costs prompt space on every chat, most on small local models, and changes a
  port. Left until this proves too weak.
- **Draft the fix without being asked.** Refused by the owner: no card they did not ask for.

## Links
- SPEC-008 II.10, II.11 (2.7), ADR-0099, ADR-0100, ADR-0102, `stacks/agents/setup_status.go`, `stacks/agents/sources/outcomes.go`.
