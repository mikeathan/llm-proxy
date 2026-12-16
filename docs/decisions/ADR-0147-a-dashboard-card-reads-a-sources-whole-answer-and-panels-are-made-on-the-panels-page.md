---
id: ADR-0147
title: A dashboard card reads a source's whole answer, and panels are made on the Panels page
status: accepted
date: 2026-12-16
subsystems: [mcp, admin-ui]
supersedes:
superseded_by:
---

# ADR-0147: A dashboard card reads a source's whole answer, and panels are made on the Panels page

## Context
On 2026-12-16 the owner could not find how to make a Garmin panel. Two things were in the way
([plan](../PLANS/cross-cutting/panels-redesign-and-read-explorer.md)):
- The Panels page only listed panels. Panels were made by asking the assistant, and a source kept for panels only (ADR-0146) never reaches the
  assistant. The one other way, a per-read offer on the source page, appeared only after values were picked and saved.
- A panel piece read a source only through the read's **picked values**, addressed by place (`values[2].value`). So a panel needed a source
  change first, and removing or reordering a picked value silently moved every panel on that read (pitfall 95).

A read with no picked values already handed a panel its whole answer under `answer`, but only up to the chat's 64 KiB bound, so the Garmin
answers above it (a night's sleep is about 90 KB) could not be read at all.

The owner accepted the plan's four recommendations on 2026-12-16 ("do your recommendations").

## Decision
1. **A card reads the whole answer.** When the owner's dashboard card is drawn, or the panel builder previews a panel, a source read answers
   with its usual text plus the whole decoded answer under `answer` (`sources.Reading.CardText`), bounded only by the read's own 1 MiB cap.
   A piece's path may point into it (`answer[6].restingHeartRate`). The panel builder makes pieces this way. The marker is explicit
   (`callHow.card`, set by `stackCaller{card: true}` in `panelView` and `panelsPreview` only): the chat, and `dryRun`, which checks a model's
   `propose_panel` draft and tells the model what a failing piece found, read as before and never see the unpicked answer.
2. **The panel builder is its own screen**, not a sheet: Agents · Tools · Panels with `?panel=new` or `?panel=<id>` in the address (and
   `source`, `read` to start on one read), so a link and Back work, as a source's `?source=` does. The data and its explorer are on one side,
   the panel with a live preview on the other. It explores HTTP sources; an MCP tool has no route that hands the screen its raw answer, so a
   chat-made panel's MCP pieces stay editable but are not explored.
3. **The Panels page stays under Agents · Tools** and gains **New panel**. Home's *Add card* catalogue gets a *New panel* entry that opens
   the builder.
4. **The per-read offers leave the source page.** The source page keeps one always-visible *Make a panel from this source* link; the offers
   move to *Ready to add* on the Panels page.

The test route also says the address it asked (date places filled) and the answer's size, and hands the screen any JSON answer up to the
read's cap to pick from (it was 64 KiB).

## Consequences
- A panel no longer needs a source change, a passphrase or a chat, so a panels-only source gets panels like any other.
- New pieces do not move when a read's picked values change. Pieces saved earlier still use `values[N]`, and pitfall 95 holds for them.
- A card's refresh decodes up to 1 MiB per source read (once per read per refresh; pieces of one read share the call).
- A piece's unit and division are the piece's own (`Piece.Unit`), not the read field's (ADR-0108, ADR-0109): a value read from `answer`
  is the service's raw value.
- `check_setup` describes a panel's pieces to the chat with the values they show (`setup_status.go` `panelDetail`), as it did before: a
  piece that shows part of the answer shows that part there too, because the owner put it on a card. A panels-only source's pieces stay
  named without values (ADR-0146).
- Must stay true: nothing that reaches a model sets `card`. `TestPanels_ACardReadsTheAnswerAndADraftCheckDoesNot` holds it.

## Alternatives considered
- **Keep picks on the read and point at them by label** - smaller, but every panel stays a source edit behind a passphrase, and labels
  can collide or be renamed.
- **Add `answer` whenever the call has no limit** - `dryRun` calls with no limit too, so the model would have seen the whole body of a read
  whose picked values exist to keep it out (Constitution II.15).
- **The builder as a side sheet** - the explorer and the preview each need width; a sheet hides the board it would sit over anyway.

## Links
- Plan: [panels-redesign-and-read-explorer.md](../PLANS/cross-cutting/panels-redesign-and-read-explorer.md).
- ADR-0097, ADR-0098, ADR-0113, ADR-0146.
