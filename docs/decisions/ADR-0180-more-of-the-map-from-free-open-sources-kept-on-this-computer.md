---
id: ADR-0180
title: More of the map comes from free, open sources, and is kept on this computer
status: accepted
date: 2026-12-24
subsystems: [places, admin-ui, tool-registry]
supersedes:
superseded_by:
---

# ADR-0180: More of the map comes from free, open sources, and is kept on this computer

## Context
The owner asked for map views (terrain, city, traffic), a panel with more about a place, saved places to jump to, more quick searches of their own choice, and thought given to what the map takes on disk and perhaps 3D (2026-12-24). Their limits: **no paid service, not even one with a free allowance**,
no metered web search for this, and a page that stays clean. ADR-0178 stands: the browser talks to this service only, and the model gets no coordinate.

## Decision
- **Views are styles over the same tiles, and two layers of Mapterhorn** (open data, no key, keeping allowed): heights for hills and 3D, and satellite pictures. Transit is drawn from the streets tiles. MapLibre draws the globe, ground and buildings, so 3D needs nothing new.
- **What is known of a place is its OpenStreetMap entry**, read from Nominatim by the place's own number: one request a second at most, kept for 14 days, and the address of the server is a setting because its policy asks that users can move away. Wikipedia and Commons add a text and a credited photo. These are plain requests, not web searches.
- **Filters read those entries**, and a place that says nothing is counted and never taken for a no.
- **A kind the tiles leave out is one request by tag to Photon**, which we use already.
- **The row of quick searches is the owner's**; every other kind waits behind *More*. What is typed there can be kept too.
- **What was looked at is kept in a file of its own, `places-map.db`**, with a limit the owner sets; areas are downloaded on a press, within OpenFreeMap's terms (3,000 tiles, 50 MB, few requests at a time), which we keep for the other layers too. The file stays out of backups.

## Consequences
- No live traffic. Every source found needs an account and a key.
- Satellite is coarse in much of the world (about 10 m a pixel at zoom 13) and close up only in some countries.
- Completeness is OpenStreetMap's: parcel lockers and depots are thin in many suburbs, and hours are only as fresh as the last edit. The panel says when the entry was last confirmed.
- A download of a very large city holds its middle, not its edge; the page says so.
- Three more public services' goodwill. Each is one constant or setting to change, and the map and search work without them.

## Alternatives considered
- **Google, TomTom, Esri, Mapbox.** Accounts, keys and allowances; ruled out by the owner.
- **Google Earth or photo-real 3D.** Only paid tiles exist for it.
- **Overpass for the entries.** Slow and often refused (learnings).
- **A map of a whole country on disk.** Tens of gigabytes and a tile builder, for a page that needs a few towns.
- **All kinds as buttons on the board.** Forty buttons; the owner asked for a clean page.

## Links
- SPEC-017 1.1; ADR-0178; learnings `places.md`.
