---
id: SPEC-017
title: Places
version: "1.0"
status: stable
last_updated: 2026-12-23
constitution_references: [I.1, II.15, IV.6]
related_specs: [SPEC-003, SPEC-016]
supersedes:
---

# SPEC: Places

## Changelog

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
- *Interesting* puts well-known places first, then what is near. The same place mapped twice within 80 m is one.

### 2.4 The map
Vector tiles of this service's own address, drawn in the theme's colours, with the searched circle marked and the rest shaded. The makers' credit is always visible. The list beside it holds the same places and works without the map; on a phone the map stays in sight above the list.
A press on the map drops a pin, and *Pin the middle of the map* does the same without a pointer. A map in a chat leaves one-finger scrolling to the page; only the newest draws itself.

### 2.5 The assistant's tool
`places_nearby(what, near, within_km)`, all optional, in a chat with the owner only. It reads and changes nothing. The model gets the first 12 places as name, kind, distance and direction. It is never told a coordinate or the name of the owner's start point, is told when the places are around the start point
and not around the owner, and is told that opening hours, prices and ratings are not known. With no position known it gets the way out (the board, the start point, or a named town) and is told not to guess.

### 2.6 What leaves the computer
| Service | Sees |
|---|---|
| OpenFreeMap (`tiles.openfreemap.org`) | which squares of the map are shown or searched |
| Photon (`photon.komoot.io`) | the name that is searched, and a position rounded to three decimals (about 100 m) |
| The model's provider | names of places and distances, which say roughly where the owner is |

Both hosts are fixed in code. An address the map's index gives is used only when it is on that same host.

## 3. Interface

| Route | Does |
|---|---|
| `GET /admin/api/places` | the switch, the position while remembered, the start point, saved places, kinds, limits |
| `GET /admin/api/places/tiles/{z}/{x}/{y}` | one tile; 204 for an empty one |
| `POST /admin/api/places/find` | `{lat, lon, around, what, meters}` → a result, kept for a day under its id |
| `GET /admin/api/places/results/{id}` | a kept result |
| `POST /admin/api/places/names` | `{text, near?}` → up to 6 places |
| `POST`, `DELETE /admin/api/places/here` | the browser's position |
| `PUT`, `DELETE /admin/api/places/start` | the start point |
| `POST /admin/api/places/pins`, `DELETE …/pins/{id}` | saved places |

The tool's card in a chat has the kind `places_map` and holds the result's id and nothing else.

## 4. Error handling
- An outside service that does not answer, is slow or limits us is said as such with *Try again*; a lookup of the map's version that fails leaves the last one in use.
- A tile is read with bounds on its size, layers and features; one that does not parse is an unreadable tile, not a failed search.
- A kept result that is gone (a day, or a restart) is said on the card; the board falls back to the start point.
