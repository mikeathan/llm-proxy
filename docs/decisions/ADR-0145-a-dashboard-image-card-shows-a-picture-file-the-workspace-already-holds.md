---
id: ADR-0145
title: A dashboard shows a picture from a workspace file, or from a tool's answer as a data address
status: proposed
date: 2026-12-15
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0145: A dashboard shows a picture from a workspace file, or from a tool's answer as a data address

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

A panel gets one more part kind, `image`: the value at its path is base64 text or a data address, and the server checks it before the page sees it (decoded size at
most 1 MB; png, jpeg, gif or webp **by its first bytes**, never by the type the answer declared; svg refused). It sends the page a `data:` address, which the page's
image rule already allows, so no route and no rule changes. A web address in an answer is never fetched: nothing in the panel code can reach the network.

## Consequences
- Easier: a snapshot or photo an agent or a device writes into a workspace can sit on Home and update when the file is rewritten.
- Harder: nothing new leaves this server and the page's image rule is unchanged. A picture that is not in a workspace still cannot be shown.
- Must stay true: neither the card nor a part carries a web address the server or page loads; a picture the page draws is from this server's own file route or a `data:` address. A picture in a panel is kept with the panel's last reading, so it is capped at 1 MB and refreshes only on the panel's own interval.

## Alternatives considered
- **Loosen the image rule to allow other hosts** — it exists so an address cannot carry data out.
- **Fetching a picture's web address for a panel part** — a tool answer is untrusted, so the address could point anywhere on the network; a same-host fetch through the source's own client would be its own decision under the Constitution. Not built.

## Links
- ADR-0124 (canvases and pinned cards), SPEC discovery-panel 2.120 and 2.132, `core/dashboard` `ImageSuffixes`.
