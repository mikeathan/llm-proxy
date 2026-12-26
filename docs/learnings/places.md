---
subsystem: places
last_updated: 2026-12-24
---

# Learnings — Places (SPEC-017)

What was tried and what happened. Read before proposing an approach in this area; add a line when a run,
eval, audit or merged phase teaches something (newest last within each section). Format and rules:
[`README.md`](README.md).

## Dead ends — do not retry without new evidence

- 2026-12-23: **Overpass for places around a point.** The public servers took seconds to a minute or refused; the tiles that draw the map already hold the places (zoom 14, layer `poi`) and answered in 0 to 5 s for Paris, Llanberis, Stonehenge and Shibuya.
- 2026-12-23: **OpenStreetMap's own raster tiles through a proxy.** Their tile policy does not allow it, and a picture has no places to read.

- 2026-12-24: **Live traffic without an account.** No free source without a key was found; the Transit view is what the open data gives.
- 2026-12-24: **Bus and train times from Transitous.** No key and no cost, but its terms want a way to contact the user in every request, and it is closed to commercial use. Only the owner can decide to send that (ADR-0181).

## Root causes and fixes that held

- 2026-12-23: **MapLibre's CSS sets `position: relative` on the element it is given**, which beat our `absolute inset-0` and left the map without height: markers fine, streets blank, no error. The element sits in a box that has the size (`PlacesMap.vue`), and the browser spec measures the canvas.
- 2026-12-23: **the map's names need no font files**: with no `glyphs` in the style MapLibre draws text with the browser's own font, so nothing more is fetched.
- 2026-12-23: **a grid without `minmax(0, 1fr)` is as wide as its widest child on a phone.** The pin's form pushed the board off the right edge while `scrollWidth` showed nothing, because the page clips sideways. Measure the control's own box, not only the page.
- 2026-12-23 (LFM2.5 24B, 3 runs of "What's interesting around me?"): one call and a right list each time. It called the start point "your current spot", so the tool now says that the place is the saved one and not where the owner is.
- 2026-12-23: **`http://<host>.local` is not a secure context**, so the browser never gives a position there; only HTTPS and localhost work. It is said before the browser is asked.
- 2026-12-24: **an empty tile is a nil body, and SQLite's `NOT NULL` refuses it.** One square of open sea stopped a whole area download with "could not be written to the disk". `shelf.go` stores an empty blob.
- 2026-12-24: **what the tiles leave out**: `shop=tyres`, `amenity=car_wash` and `amenity=post_depot` are not in OpenFreeMap's `poi` layer; post boxes, parcel lockers, garages, recycling and vets are. Photon's `reverse` with `osm_tag` finds the missing ones, but only those with a name.
- 2026-12-24: **a streets tile is 110 KB on average in a suburb and 310 KB in central London** (86 tiles, 26 MB for 5 km). An estimate made from the first said "at most 9 MB". `fullBytes` in `layers.go` is the large-city figure.
- 2026-12-24: **ranking by languages puts universities before museums** in a city, since a university's name is translated more often. What is not usually a sight counts for half (`fame`, `find.go`).
- 2026-12-24: **buildings in 3D seen from far are black specks**: thousands of dark walls a pixel wide. 3D moves to zoom 15.3 and uses a soft light (`mapStyle.ts`).
- 2026-12-24: **the tool texts have almost no room left**: all built-in tools together may take 30,000 characters (13,000 as stubs) and take 29,996 (12,996). A new argument has to be paid for with a shorter text.
- 2026-12-24: **the Fetch port does not say why a request failed**, so a missing satellite tile and a server that cannot be reached look the same. Remembering "no such tile" for 7 days left blurred squares after a short break of the connection; `goneLife` (`tiles.go`) is now one hour.
- 2026-12-24: **a loop that checks the module's switch only between areas went on for a whole area after it was switched off**, and a reset during a download made the map's file again. `ConfigChanged` stops the download, and `eraseMap` waits for the loop before it closes the file (`areas.go`, `storage.go`).
- 2026-12-24: **Satellite is blurred close up in the United Kingdom, and that is the source, not a fault**: Mapterhorn answers 404 below zoom 13 for Sheffield and London and has at least zoom 17 for Zurich. No sharp source without an account was found; the Environment Agency's open aerial photos are project by project and come as files to download. The map says so instead. **Trap:** MapLibre tells nobody about a tile that answered 404 (`tile_manager.ts`), so `usePictureDepth.ts` asks for the middle one itself.
- 2026-12-24: **the route service moves an end to the nearest way, however far, and still says Ok**: a point in the Atlantic became a walk along the coast of Spain (2.8 MB of answer). `waypoints[].distance` says how far it was moved; `awayFromWay` (`directions.go`) reads it.
- 2026-12-24: **one route asks for a lot of noise**: a 1.2 km walk came as 25 steps. Nameless `new name` steps and the far side of a roundabout are added to the step before (`isMoreOfTheSame`, `steps.go`). Manchester to London by car is 82 KB and 4,037 points.
- 2026-12-24: **a panel taller than a phone's screen opened with its way back under the map**: `scrollIntoView({block: "nearest"})` may line up its end. Where the page scrolls, `PlacesBoard.vue` uses `start`; the browser spec asks what is under the button.
- 2026-12-24 (phone layout, owner feedback): five rows of controls stood above the map. The second search field was the same search as the one in *More*, so a phone leaves it out. **Trap:** a sheet opened from inside the sticky map would be under the bottom tabs (the map's `z-10` holds it), so the map's views open in place.
- 2026-12-24 (phone, owner feedback): the list under a 42dvh map left no way to see the whole map; it is now one line until asked for. **Traps:** a `position: sticky` box is a stacking context even without a z-index, so the sheets opened from it slid under the bottom tabs (`.places-foot:has([role="dialog"])`, `PlacesBoard.vue`); a map that gets smaller keeps its middle, so a place near its edge leaves the sight, and centring on it made the board offer *Search this area* (`keepInSight`, `usePlacesMap.ts`, moves only as far as needed and goes back).
- 2026-12-24 (phone, owner: "more map"; they suspected the bottom menu): **measured before anything was moved**, share of the screen that is map and can be moved, at 390x844 / 360x640. At rest 44 / 27 % (57 / 44 % once scrolled), beside a place 30 / 22 %, beside a route 28 / 19 %. The bottom tabs were 56 px (7 %); the dashboard's title and tabs with the field and categories were 246 px, the tools and the line 93 px. All of it moved or floats now: 73 / 64 %, 53 / 47 %, 60 / 50 %. **Traps:** MapLibre's `setPadding` ends a movement that has begun, and so does a second movement from `resize`, so closing a route and its place quickly left the map at the route (`atRest`, `usePlacesMap.ts`); a mouse drag that ends over something floating is told to the map only with the next move of the mouse (a finger is not affected).
- 2026-12-26 (could the Lab build a real city from these tiles? yes, tried outside the repo): layer `building` at zoom 14 has outlines, `render_height`, `render_min_height` and sometimes `colour`. A square of 1.2 km holds 1,000 to 2,400 buildings, 60 to 180 KB zipped as plain numbers, and ran at 60 pictures a second in the Lab's stage (47,000 to 124,000 triangles). **A height of 5 mostly means "not known"**: 4% of the buildings in lower Manhattan, 26% in the City of London, 39% in Paris, 50% in Tokyo, all of them in a London suburb, where many houses are missing too. Heights must be guessed there.
