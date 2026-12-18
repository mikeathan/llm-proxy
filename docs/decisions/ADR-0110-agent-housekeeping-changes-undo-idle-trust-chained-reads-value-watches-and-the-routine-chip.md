---
id: ADR-0110
title: Agent housekeeping: a change ledger with undo, idle items, a trust check, chained reads, value watches and a routine chip
status: proposed
date: 2026-12-04
subsystems: [mcp, admin-ui]
supersedes:
superseded_by:
---

# ADR-0110: Agent housekeeping: a change ledger with undo, idle items, a trust check, chained reads, value watches and a routine chip

## Context
The Agents stack lets the owner and the assistant add HTTP sources, panels and MCP servers. After ADR-0098 to ADR-0109 nothing recorded what
changed, nothing said what had gone unused, nothing looked at an address before it was trusted, a read could not use another read's answer, and
nothing watched a number. The owner asked for all six, secure and cheap for the service and the models (2026-12-04).

## Decision
All six are done **in code, with no model call**; the only prompt change is a short idle note the capability answer gains when an item is idle.
- **Change ledger.** Every save of sources or panels is recorded at the single save funnel (`ledger.go`): the item before and after, newest 20,
  each at most 32 KB. A sealed key is stripped (`scrubSource`), so the ledger never holds a key. `POST /admin/api/agents/changes/undo` (step-up)
  takes the change's time (`{"at": ...}`) and reverses it **only if it is the latest change of its item** (404 if gone from the list, 409 if the item
  was changed again) and only if the item still equals what that change left (409 otherwise). An Undo button therefore never reverses someone
  else's change, and a removed item is restored the same way. A removed source comes back without
  its key unless the sign-in is unchanged, and says to type it again.
- **Idle items.** A use of a source, a panel view or an MCP tool is noted in memory and flushed to `agent-usage.json` every 10 minutes and at
  Stop. An item unused for 30 days is listed, on the capability panel too. `POST /admin/api/agents/keep` (step-up) pins one. Nothing is removed
  by the stack.
- **Trust check** (`sources/trust.go`). A static review in fixed words of a source's address and sign-in, an API description and an MCP address:
  plain http over the internet, a key sent over http, an action word in a GET path, a token-shaped query value, a key sent to another host. It
  never calls anything; findings ride on the list, test and discover answers.
- **Chained reads** (`sources/chain.go`). A read may name another read of the same source; its `{label}` places are filled from that read's
  picked values. One step, same host, values match `^[A-Za-z0-9._~-]{1,128}$`, whole numbers only, at most 4 places, no chains of chains, no
  list, object or bool.
- **Value watches** (`valuewatch/`, `values.go`). A watch names a source read and one picked number, a line (above, below, changes) and an
  interval (5 minutes to a day, at most 20). The picked value is named by its **path** in the answer, never its label, so renaming a label does
  not break the watch. A watch is made from the number on a dashboard card (**Watch this**, only for a number an HTTP source read picks out);
  the card shows what watches it, and the source's page lists it with Stop. There is no form on Agents · Tools. The stack's existing loop gains a one-minute tick that makes at most 4 checks per tick within a 20 s
  budget through the guarded, cached reader. A message is fixed words with the picked value, sent through the **Notify port** to every enabled
  connector; the state is kept in `agent-values.json` so a restart does not repeat a message, and a watch that cannot read says so once.
- **Routine chip.** When one chat reads the same saved source read in a second turn and `draft_setup` is offered but has not run, a fixed next
  step offers "Make <read> a routine". The repeat is counted from the chat's own history (`nextsteps.PastReads`); the sentence is built only from
  names that pass the saved-name rule.

New scheduled work is the one thing here the owner should confirm: a watch runs on its own, on a loop, after the owner saves it. It is bounded
(count, interval, per-tick budget), read-only (GET through the guarded reader) and talks only to the owner's own connectors.

## Placement (amended 2026-12-04, v0.168.0)
The first screen put every feature in one Housekeeping panel on Agents · Tools, which broke ADR-0089 (a stack page is for setup; reading and
deciding are on the dashboard). Now: Undo is a notice with an Undo button after a save, delete or turn-off (10 s, kept while hovered), plus
**Recently removed · Restore** under the sources and panels lists; deleting a dashboard card puts the card back where it was on Undo. Idle
notes and Keep sit on the item itself. Watches start from the number. Agents · Tools is split into MCP servers, HTTP sources and Panels, and an
HTTP source opens in a list-and-detail layout (Connection folded, reads as names with one open). Not built: asking for a watch in chat.

## Consequences
- Manifest: `Storage` gains three files, `Requires` gains the Notify port, and 6 new routes (all non-GET are step-up).
- Core's `models.AgentsConfig` mirrors `value_watches` and a read's `from`; the round-trip test guards both.
- The routine chip is offered once per chat (the second turn only), never from an answer's text.

## Amendment 2026-12-18 (proposed: in force when the owner merges the pull request that carries it)
**A watch can be asked for in chat, started from a card, and set on a "moves by more than N percent" line and on this computer's use.** Feature Builder rung 1
(`docs/PLANS/cross-cutting/panels-rung1-threshold-alerts.md`); this reverses the line "Not built: asking for a watch in chat" above.
- **`propose_watch`** (Agents stack tool, name in the SDK beside `propose_panel`). It checks the watch (`Normalize`, `Validate`, the saved source or the core read, a
  copy already listed, the list bound, a connector switched on), **reads the number once** and hands the chat a `watch_draft` card; it writes nothing. The model never
  picks the watch's name (a free one is made from the label). A source kept for panels only is refused, because the dry run hands a value to the model (ADR-0146). Every
  refusal is worded so the model can correct the call; a number that cannot be read is refused, never taken for 0.
- **The card** (attended web chat, as `propose_panel`'s is) says the watch in one sentence with the number now and where the message goes. **Start watching** is the
  same signed-in save as "Watch this" on a number card (ADR-0150: no passphrase, so the card asks for none); the server checks the watch again on save. The assistant cannot press it.
- **Cost.** The tool is about 1.06 KB (description 610 + schema 448 bytes) on every request, against `propose_panel`'s 3.25 KB, and is offered only when something can be
  watched (this computer, or an enabled source with a read that picks a number). A stack tool is already dropped on a small window.
- **A fourth line, `moves`**: fires when the number moved by more than N percent since the look before (N above 0; a first look or a last value of 0 never fires).
- **A watch on a core read** (this computer's use, ADR-0118 amendment): `source` `@core`. Such a watch is listed on the Sources page under "Watching this computer" with
  Stop, so it can be found when its panel is gone or it was started from a chat, and it keeps looking while HTTP sources are off.
- **Not built:** "report this number at 8 pm with its change" (a report, not a crossing; it stays an automation draft).

