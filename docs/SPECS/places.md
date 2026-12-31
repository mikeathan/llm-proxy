---
id: SPEC-017
title: Places
version: "1.9"
status: stable
last_updated: 2026-12-31
constitution_references: [I.1, II.15, IV.6]
related_specs: [SPEC-003, SPEC-016]
supersedes:
---

# SPEC: Places

## Changelog

- **1.9 (2026-12-31)** — Proposed, not built (ADR-0216): a places history sent by the owner's phone (2.7).
- **1.8 (2026-12-26)** — ADR-0192: the Lab reads the name search and the streets tiles for an experiment that names a city (2.6).
- **1.7 (2026-12-24)** — On a phone the map has the whole screen under the top strip: the bottom tabs become a *Menu* button, the field and the categories float over the map, the tools and what was found are one line, and a place or a route opens low (2.4).
- **1.6 (2026-12-24)** — On a phone the map takes the space: what was found is one line that opens the list, and a press on the empty map clears an open place or list (2.4).
- **1.5 (2026-12-24)** — A phone shows the map after one field and one row of categories. Streets are quieter, found places are dots in the accent colour, and the middle of the search is a blue dot.
- **1.4 (2026-12-24)** — *Directions* on a dropped pin too, and one button on the board for a way between any two addresses (2.3c).
- **1.3 (2026-12-24)** — ADR-0181: the way to a place, walking, cycling or driving, in a view that opens from the place's details (2.3c).
- **1.2 (2026-12-24)** — Satellite says where its pictures end, and links to the same spot in Google Maps.
- **1.1 (2026-12-24)** — ADR-0180: views of the map (City, Transit, Terrain, Satellite, 3D), a panel with what is known of a place, filters on what a place must have, more kinds and a row of quick searches the owner chooses, saved places with notes and a quick panel, the map kept on this computer with a limit, and areas saved for use offline; `place_details`.
- **1.0 (2026-12-23)** — First version (ADR-0178): the Places stack, the *Around me* board, `places_nearby`.

## 1. Intent

The owner asks what is around them, on a board or in a chat, and sees it on a map. Where they are stays with them as far as that is possible, and the page says what does not.

## 2. Functional requirements

### 2.1 The switch
One module, `places_map`, off until the owner switches it on (`places.enabled` in the settings). While it is off no route asks an outside server, the tool is not offered and the board points at the switch.

### 2.2 Where a look around starts
In this order: the result a link names; the browser's position while it is remembered; the start point; nowhere. The owner can also search a town, drop a pin or choose a saved place.
- The browser is asked only when *Use my location* is pressed. The position is posted in a body, kept in memory for 30 minutes, and forgotten on *Forget my location* and on a restart.
- The start point and up to the stack's limit of saved places are written to the stack's own file by a button that says so. A factory reset erases them.
- A browser gives no position on plain HTTP. The board says so before asking and links to the HTTPS guide.

### 2.3 What is found
- Words that are a kind of place (`kinds.go`) are answered from the points of interest of the map's tiles; other words are looked up by name.
- A circle of 200 m to 5 km, 1.5 km by default. One look reads at most 100 tiles in 25 s and shows at most 60 places; `total` says how many there were. A circle that needs more is made smaller and a note says so. Tiles that could not be read are named in a note, never passed over.
- *Interesting* puts well-known places first, then what is near; a place that is not usually a sight (a university, a church) counts for half. The same place mapped twice within 80 m is one.
- **Kinds the tiles leave out** (tyre shops, car washes, parcel depots) come from one request to the name search by OpenStreetMap's own tag. It knows only what has a name, nearest first, at most 50.
- **What a place must have** (`needs.go`: open now, wheelchair access, diets, outdoor seating and more, or a cuisine) is read from the OpenStreetMap entries of the first 80 places. A place whose entry says nothing is left out and counted in a note: "does not say" is not "no".

### 2.3a The row of quick searches
The row starts with six kinds. *More* lists every kind under its heading; a press on a name searches, a press on + keeps it in the row. Words that are no kind ("Amazon locker") can be searched and kept the same way. At most 24; an empty row goes back to the first six. Everything else stays behind *More*, so the board does not fill up.

### 2.3b What is known of a place
Choosing a place in the list, on the map, among the saved ones or by name opens its panel in place of the list. It shows what the OpenStreetMap entry says (address, phone, website, opening hours and whether it is open by the clock of the place, facts), and for a well-known place the start of its Wikipedia article and a photo with its author and licence.
From there the owner saves it, looks around it, asks the assistant or presses *Directions* (2.3c). An entry is kept for 14 days. Hours that cannot be read are shown as written and never guessed.

### 2.3c The way to a place
*Directions* stands in a place's details and in the panel of a dropped pin, which fill in the destination, and once on the board, which takes the pin or place that is open and otherwise leaves it to be chosen; the resting board shows nothing else of routes. The route view takes the place of the panel or the list and holds everything about the route: the two ends, how to travel (walk, cycle or drive, remembered in the browser), the time, the distance and the steps, which are folded until asked for.
- The start is the browser's position while it is remembered, else the start point, else nothing. Either end can be changed to the browser's position, the start point, a saved place, a place by name, or a press on the map; the ends can be swapped. A position asked for here is used for the route only and is not told to the server's memory or the assistant.
- While both ends are known the map shows the route alone, with the saved places, and fits it. A press on the map then changes nothing. *Back*, or a new search, closes the route: its line and marks go, and *Back* also puts the map where it was. The search, the filters and the map's view stay as they were.
- A time is always shown with what it does not know: there is no live traffic, and closures are not known. There are no bus or train times.
- An end that is more than 100 m from any way is said; more than 5 km is refused, because the service moves a point at sea to a far coast. The ends may be 100 km (walk), 300 km (cycle) or 1,000 km (drive) apart in a straight line.

### 2.4 The map
Vector tiles of this service's own address, drawn in the theme's colours, with the searched circle marked and the rest shaded. The makers' credit is always visible. The list beside it holds the same places and works without the map; on a tablet the map stays in sight above the list.

On a phone the board has the whole screen under the top strip, and the page does not scroll. The strip holds *Menu* (every destination of the app, in place of the bottom tabs), the choice of dashboard board and *Edit*; editing brings the usual page and the tabs back until *Done*. Every other page keeps its tabs.
One field (a town or landmark, with *Use my location* beside it) and one row of categories float over the map; words for anything else are searched from *More*. The map's own buttons, its middle and what it fits stay below what floats. Under the map one line says how much was found and opens the list; beside it are Directions, filters, saved places and the distance, as pictures with names for a screen reader (`PlacesTools.vue`). *Map on this computer* and *Pin the middle of the map* stand at the top of the list.
A place, a pin, a route or the list opens under the map, which becomes smaller, keeps what was chosen in sight and goes back to where it stood. While one is open the line and the categories step aside, and over a route the field too. A place opens low, with its name, whether it is open and what can be done, and a route with its time and distance; *Show more* gives them more of the screen, with the photo, the ends of the route and its steps. While a place or the list is open, a press on the empty map closes it and drops no pin. *Back* leads to the list when the place was chosen with the list open, else to the map.
At 390 by 844 at least 68 % of the screen is map that can be moved at rest, 48 % beside a place and 52 % beside a route (`places.visual.spec.ts` measures it).
A search that failed, found nothing or has nowhere to start is shown without a press, and where the map cannot be drawn the list is open.
The views are City, Transit (rail lines, stations and stops), Terrain (shaded hills and peaks) and Satellite; 3D adds the shape of the ground, buildings and turning, moves close enough to see them, and goes back when it is switched off. The choice is kept in the browser. There is **no live traffic**: every source of it needs an account and a key.
A deeper satellite picture than the area has is the one above it, stretched, and the map says *No closer pictures here*. The Satellite view has a link that opens the same spot in Google Maps, in a new tab; nothing is asked of Google until it is pressed. A map that was moved by hand offers *Search this area*.
A press on the map drops a pin, and *Pin the middle of the map* does the same without a pointer. A map in a chat leaves one-finger scrolling to the page; only the newest draws itself.

### 2.4a Saved places
Up to 200, each with a name and, if the owner wants, a note, a group and a star. *Saved* lists them; a press goes there and opens the panel, and the glass looks around it. Coordinates can be typed there too. Removing one can be undone.

### 2.4b The map on this computer
Tiles and entries that were looked at are kept in `places-map.db`, up to a limit the owner sets (500 MB at first, 5 GB at most), the longest unused leaving first. A streets tile is fetched again after 30 days and a hill or satellite tile after a year; when that fails the kept one is shown.
An **area** (1 to 25 km around a point; streets, hills, satellite) is downloaded when the owner presses *Download*, after its size is said, and stays until they remove it. One download takes at most 3,000 tiles and 50 MB for each kind of map, from the middle outwards, three requests at a time (the map service's terms); what did not fit is said.
All areas together take at most 2 GB. A download goes on after a restart; switching the module off stops it at once, and it goes on when the module is on again. The file is not in a backup, because it can be fetched again, and a factory reset deletes it.

### 2.5 The assistant's tools
`places_nearby(what, near, needs, within_km)`, all optional, in a chat with the owner only. It reads and changes nothing. The model gets the first 12 places as name, kind, distance and direction. It is never told a coordinate or the name of the owner's start point, is told when the places are around the start point
and not around the owner, and is told what is not known: prices and ratings always, opening hours unless they were read. With no position known it gets the way out (the board, the start point, or a named town) and is told not to guess.
`place_details(place)` takes the number of a place in the last list, or a name and town, and gives what the panel shows, as data written by others and without a coordinate. Where a name can mean several places it says which one it took and names the others.

### 2.6 What leaves the computer
| Service | Sees |
|---|---|
| OpenFreeMap (`tiles.openfreemap.org`) | which squares of the map are shown or searched, or make a city in the Lab |
| Photon (`photon.komoot.io`) | the name that is searched, and a position rounded to three decimals (about 100 m); for the kinds the tiles leave out, which kind; the name of the city an opened experiment of the Lab is set in, without a position |
| Mapterhorn (`tiles.mapterhorn.com`) | which squares are shown in Terrain, Satellite and 3D |
| Nominatim (`nominatim.openstreetmap.org`, or `places.place_lookup_url`) | which places are opened or checked for a filter, by their number; at most one request a second |
| FOSSGIS's OSRM (`routing.openstreetmap.de`) | only after *Directions* is pressed: both ends of the route, rounded to four decimals (about 10 m), and how the owner travels; at most one request a second. It keeps requests in its log |
| Wikidata, Wikipedia, Wikimedia Commons | which well-known places are opened; the text and the photo are fetched here, not by the browser |
| Google Maps | nothing, unless the owner presses its link in the Satellite view; the browser then opens the spot in sight |
| The model's provider | names of places and distances, which say roughly where the owner is |

None of them needs a key or costs money, and none is a web search. All hosts but Nominatim's are fixed in code; that one is the owner's to change (https only). An address the map's index gives is used only when it is on that same host.

### 2.7 History from a phone (proposed, not built)

Nothing in this section is true of the service yet (ADR-0216). The rest of this SPEC is.

**Switch.** A module of its own, off until the owner switches it on. Switching it off refuses the phone and keeps what is held.

**Pairing.** The owner makes a pairing code (step-up) and pastes it into the app. It holds the address, the phone's token and the key. No camera is needed. **The code is made from the home address or on this computer, never through a public name:** whatever ends TLS there would see both token and key. A history page opened through a public name can likewise be read by whatever ends TLS. Behind Cloudflare Access the app also needs Cloudflare's own service token, a second secret that is cancelled separately. Terms of the path: SPEC-014 I.5.

**Kept.** Finished stays, and positions on the way unless the phone keeps places only; each with its own time and accuracy. No place name is sent. The stay that goes on now is not sent. Private places are left out on the phone. The same record twice is kept once.

**How long.** Positions on the way are removed after 30 days, the same as the app keeps after sending; stays are kept until deleted.

**Backups** hold the history, sealed. A backup carries no key, so it opens only with the master key; restoring an older one brings deleted records back.

**Deleting.** By record, place, day, range or all, on the page; and by the phone for what it sent. What was deleted does not come back from a later batch. More than one record asks for the passphrase again. A factory reset erases the history and every pairing.

**The sections of *Around me*** (only with the module on; without it the board is as it is):

| Section | Shows |
|---|---|
| **Day** | A timeline of stays and trips beside the map, with a date picker; name, correct or delete a stay |
| **Places** | Places visited, by visits and by time, with the first and last visit |
| **Trends** | Time at each place and on the way, by week and month, and the usual days and hours |
| **Phone** | Pairing, the last upload, what was refused, cancel the phone's access |
| **Privacy** | What is kept and for how long, delete |

Positions are rough, so a route is drawn as separate points or a dashed line, never as exact roads.

**Words of the module** (the Places map keeps its own, which stay true for browser positions):
- Watches: "Takes in the stays and rough positions your paired phone sends."
- Never: "It does not ask your phone or browser where you are, and nothing of your history is sent to a model, though the map service sees which areas you look at."

Until this is built the map module's "It never follows you" stands as written. When it is, that sentence is to read "The map never follows you" and the rest as now.

## 3. Interface

| Route | Does |
|---|---|
| `GET /admin/api/places` | the switch, the position while remembered, the start point, saved places, kinds, limits |
| `GET /admin/api/places/tiles/{layer}/{z}/{x}/{y}` | one tile of `streets`, `terrain` or `satellite`; 204 for an empty one, 404 where the layer has none that deep |
| `POST /admin/api/places/find` | `{lat, lon, around, what, meters, needs?, check?}` → a result, kept for a day under its id |
| `GET /admin/api/places/results/{id}` | a kept result |
| `POST /admin/api/places/names` | `{text, near?}` → up to 6 places |
| `POST`, `DELETE /admin/api/places/here` | the browser's position |
| `PUT`, `DELETE /admin/api/places/start` | the start point |
| `POST /admin/api/places/pins`, `PUT`, `DELETE …/pins/{id}` | saved places |
| `POST /admin/api/places/details` | `{id}` → what is known of one place |
| `POST /admin/api/places/directions` | `{from: {lat, lon}, to: {lat, lon}, by}` (`walk`, `cycle`, `drive`) → `{by, meters, seconds, line, steps, notes?}`; `line` is longitude first. Nothing of it is kept |
| `GET /admin/api/places/photos/{photo}` | a photo, under a name made for the answer that offered it |
| `PUT /admin/api/places/quick` | `{quick: [{what, label}]}`: the row of quick searches |
| `GET`, `PUT /admin/api/places/storage`, `DELETE …/storage/cache` | what the map takes, its limit, clearing what is not saved |
| `POST /admin/api/places/storage/guess` | the most an area may take, before anything is fetched |
| `POST /admin/api/places/areas`, `DELETE …/areas/{area}`, `POST …/areas/{area}/again` | saved areas |

The tool's card in a chat has the kind `places_map` and holds the result's id and nothing else.

## 4. Error handling
- An outside service that does not answer, is slow or limits us is said as such with *Try again*; a lookup of the map's version that fails leaves the last one in use.
- A tile is read with bounds on its size, layers and features; one that does not parse is an unreadable tile, not a failed search.
- A route that did not come is said with *Try again* and a link to OpenStreetMap. "There is no way" and "too busy" cannot be told apart, and the message names both.
- A kept result that is gone (a day, or a restart) is said on the card; the board falls back to the start point.
