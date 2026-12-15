---
id: ADR-0145
title: A dashboard image card shows a picture file the workspace already holds
status: proposed
date: 2026-12-15
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0145: A dashboard image card shows a picture file the workspace already holds

## Context
A pinned canvas card (ADR-0124) draws svg, Mermaid or a 3D scene from a text file the pin wrote. The owner asked whether the dashboard can show a picture,
such as a snapshot a device saved to a workspace. It could not: a panel part is number, status, text, list, table or chart, and the card kinds above are all
text. The admin page's image rule is `img-src 'self' data: blob:` on purpose (SPEC 2.120: a picture address on another server can carry data out), so a
picture cannot be loaded from anywhere but this server.

## Decision
We will add one card kind, `image`: a card that names a raster file (`.png`, `.jpg`, `.jpeg`, `.webp`, `.gif`) in a workspace and draws it from the file
route that already serves such files (`?raw=1`, a fixed extension table, no sniffing). The file viewer shows **Pin to dashboard** on such a file; the pin
writes nothing, the card keeps the reference, and the picture is fetched again whenever the card comes back into view. The server validates the suffix
against the kind exactly as it does for the other kinds; svg stays its own kind and is never an image suffix. A test keeps the card's suffix list inside the raw route's table.

## Consequences
- Easier: a snapshot or photo an agent or a device writes into a workspace can sit on Home and update when the file is rewritten.
- Harder: nothing new leaves this server and the page's image rule is unchanged. A picture that is not in a workspace still cannot be shown.
- Must stay true: the card never carries a web address; the server never fetches one for it.

## Alternatives considered
- **Loosen the image rule to allow other hosts** — it exists so an address cannot carry data out.
- **An image part in a panel that the server fetches from a source or device** — possible later by returning the picture as a `data:` address from the source's own client (no new route, no new rule), but it is a network change under the Constitution and is its own decision.

## Links
- ADR-0124 (canvases and pinned cards), SPEC discovery-panel 2.120 and 2.132, `core/dashboard` `ImageSuffixes`.
