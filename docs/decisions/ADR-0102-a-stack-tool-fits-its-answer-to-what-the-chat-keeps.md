---
id: ADR-0102
title: A stack tool fits its answer to what the chat keeps, and a cut answer says what to do next
status: proposed
date: 2026-12-03
subsystems: [mcp]
supersedes:
superseded_by:
---

# ADR-0102: A stack tool fits its answer to what the chat keeps, and a cut answer says what to do next

## Context
"List all movies from jellyfin" failed twice on vertex (conv_20261203161436, Qwen local; conv_20261203163101, DeepSeek cloud). The
`movies` read picked no values, so its 74 KB answer was cut at 64 KB by the source and again by the chat to its result cap (3,000
characters on the local model, about 11.7 K on the cloud one), out of the middle. The model saw about two movies and no total. Neither
marker said what to do next ("Use targeted tools to access specific segments"), so the model went around the source: curl from the
terminal, a file in `/tmp`, and a login attempt with `admin` and an empty password (`docs/learnings/mcp.md`, 2026-12-03). The stack could
not know the chat's limit: it crosses as `CallDynamic(ctx, name, args)`.

## Decision
We will pass the chat's limit to a stack tool as advice on the call: the core sets `stacksdk.WithResultChars(ctx, cap)` from the run's
result cap, and a stack reads `stacksdk.ResultChars(ctx)` (zero when none, as for a panel). An HTTP source's answer is fitted to it
(`stacks/agents/sources/fit.go`): the longest list (a picked value or a top-level key of the answer) keeps as many whole items as fit and
says `shown: "n of N items of <key>"`; an answer with no list is replaced by its top-level keys; a text answer keeps its start. Every
shortened answer carries a note that tells the model to draft with `propose_source` a same-name read that picks the values the question needs (for a list,
`Items[*].Name`, named from `pick_examples`), never to fetch the address
another way. `propose_source` gives that list example. *Amended 2026-12-04 (ADR-0106):* the note and the tool now draft in the same reply, with no
yes first (a draft is only a card the owner reviews and saves); the 2026-12-03 rule "draft only on a yes / no card the owner did not ask for" is
reversed for a cut or missing answer.

*Amended 2026-12-04:* fields that pick from one list are read as rows, not as one list a field (`stacks/agents/sources/rows.go`). The picker keeps an entry only for the items that have the value, so on vertex the saved `movies` read gave 99 titles, 99 years, 92 ratings and 93 runtimes and every later rating belonged to another movie; a cut also kept the first n of only the longest list. A row keeps a missing value as `null`, so nothing shifts and a cut cuts whole items.

## Consequences
- The answer the model reads is always whole JSON within the chat's cap, so the agent's own cut never cuts a source answer.
- The limit rides on the context, like a deadline, not in the plain-data request. A stack run in another process later must carry it.
- MCP tool results still use their own cut at 256 KiB (`mcpclient.Result`); they can read the same limit when one needs it.

## Amendment 2026-12-04: a cut list is a sample of at most five items
vertex (v0.164.0 live check, conv chk_a_1796394887056, Qwen3.6): "list all films on jellyfin" returned "27 of 99 items of rows"; the model drafted the
card but also wrote a 26-row table whose titles (The Matrix, The Shawshank Redemption, a repeated Return of the King) are not in the alphabetical rows the tool
returned (they end at "Finding Nemo"), so it filled the list from memory. A screenful of rows reads as the answer. `fitList` now keeps at most
`maxCutSample` (5) items, the count stays in `shown`, and the note says the rows are a sample and the rest must never be written from memory. Not proven on
vertex: that check is open. Rejected for now: a fixed reply written by the core after a cut read (changes the output path and needs a stored event); it is the
next option if a sample still gets tabulated.

## Amendment 2026-12-07: an object answer keeps its shape
The fit had two ways to fall to bare key names: no list at the top of the answer, or a top-level list whose siblings alone exceed the limit (so not even zero items fit). Both left the model with eight names (a "New & Popular" read on vertex, 2026-12-04) and no path to name in a redraft. `shape` now adds `parts` and `pick_examples` (SPEC-008 2.19), built from lists at the top or one level down, bounded and cut by halving with the keys. A key name is the remote's own text, so only a name that passes `nameShown` (at most 64 characters, no control or format character, no dot or bracket) is shown in `keys`, `parts` or `pick_examples`; the rest are counted and left out, not cut (a cut name is a key that does not exist). A list inside each item of a list is included (`rows[*].items[*].title`, from the first item). Plan: `docs/PLANS/cross-cutting/source-read-object-shape.md`. Not yet run live.

## Alternatives considered
- **A `pick` argument on the source tool** (the model chooses a path at call time). Rejected for now: the reads stay the owner's (ADR-0098).
  The fit plus a redraft gets the same answer, with the owner's say.
- **Only better cut wording.** The model would still see two movies and no count.
- **A new parameter on `CallDynamic`.** Changes every stack's interface for an advisory number.

## Links
- `docs/learnings/mcp.md` (2026-12-03), SPEC-008 2.6, `stacks/sdk/ports.go` (`WithResultChars`), `backend/internal/core/toolregistry/dynamic.go`.
