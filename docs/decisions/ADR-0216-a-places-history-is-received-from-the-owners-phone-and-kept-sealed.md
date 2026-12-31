---
id: ADR-0216
title: A places history is received from the owner's phone and kept sealed
status: proposed
date: 2026-12-31
subsystems: [places, platform]
supersedes:
superseded_by:
---

# ADR-0216: A places history is received from the owner's phone and kept sealed

Proposed: in force when the owner accepts it. Nothing of it is built.

## Context
The owner wants places visited, history and trends in *Around me* (2026-12-25). A browser gives no position in the background, so an app of
the owner's own (`onestack-android`) notes stays and rough positions, and will send them in batches. Today the service keeps a position in
memory only (SPEC-017 2.2, ADR-0178) and says of Places "It never follows you". A history on disk and a caller that is not a signed-in
person change both, and Constitution I.5.

## Decision
We will keep the history in a module of its own in `stacks/places`, **off until the owner switches it on**, with its own file
(`places-history.db`) and its own words about what it keeps. Browser positions stay as they are: memory only.

- **One receiving path, owned by the core:** `POST /api/v1/places/history`. A stack's route always needs a signed-in caller, and that stays.
  The one sign-in middleware checks a phone token on this path, and the core hands the opened batch to the stack. Terms: SPEC-014 I.5.
- **A token may add, and may delete what its own phone sent.** It reads nothing and reaches nothing under `/admin/api/`.
- **The body is encrypted and authenticated** with a key that travels only in the pairing code, pasted once, and never in a request.
  Something that ends TLS on the way (Cloudflare) can then neither read a batch nor make one. The exact scheme is settled when it is built,
  with what both sides already have: the app takes no new library without the owner's yes.
- **Coordinates are sealed record by record** through the `Vault` port. Times stay readable, so days can be listed.
- **Deleted stays deleted.** The service remembers the id of a deleted record, and for "delete all" the time before which it takes nothing,
  so a repeated or late batch cannot bring it back. A factory reset erases the history and every pairing.
- **No assistant tool, and no lookup of a visit's name outside.** Names come from saved places and the kept map tiles; a visit they cannot name
  stays unnamed. Showing a stay on the map tells the map service which area is looked at, as any map view does (SPEC-017 2.6).

The behaviour is in SPEC-017 2.7.

## Consequences
- The service holds where the owner has been. Whoever has the running service, or its disk and master key, can read it.
- One more path answers without a sign-in session; the route test gets a class for it.
- Moving to another computer needs the kept copy of the master key (ADR-0166), or the sealed history cannot be opened.
- Positions are kept 30 days and stays until deleted. Backups hold the history, so a lost disk does not lose it, and a deleted record stays in
  older backup files. The owner chose both on 2026-12-31.
- The history costs disk space that grows with time; the data page shows it.

## Alternatives considered
- **A stack route with an admin script token** — a lost phone would hold a key to the control plane.
- **Reusing the webhook path** — made for chat platforms: one secret for each connector, and it starts agent runs.
- **A public-key scheme** — hides the batch, but does not show who made it, so the token alone would let the one in the middle write.
- **Existing trackers or a Google Timeline export** — refused by the owner, or need an address open with no token.
- **One sealed document for each batch** — the vault is for small values (4,096 bytes), and one record could not be deleted.

## Links
- SPEC-017 2.7, SPEC-014 I.5; ADR-0178, ADR-0032, ADR-0166.
- [Handoff](../PLANS/cross-cutting/places-history-handoff-2026-12-31.md).
