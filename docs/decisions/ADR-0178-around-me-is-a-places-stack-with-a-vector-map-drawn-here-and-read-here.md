---
id: ADR-0178
title: Around me is a Places stack, with a vector map that is drawn and read here
status: accepted
date: 2026-12-23
subsystems: [places, admin-ui, tool-registry]
supersedes:
superseded_by:
---

# ADR-0178: Around me is a Places stack, with a vector map that is drawn and read here

## Context
The owner wants to ask what is interesting around them, see it on a map and drop a pin (2026-12-23). That needs four things the service did not have: a position, a source of places, a way to find a town by name, and a map. The rules that stand: the page loads
nothing from another server (`adminCSP`), all outside traffic goes through the guarded fetch (I.1 to I.3), a stack uses only the SDK (IV.6), and what an outside source says is data (II.15).

## Decision
- **A stack of its own, `stacks/places`**, with one module that is **off until the owner switches it on**, one board, *Around me*, and one tool, `places_nearby`. No separate agent: the assistant picks one tool, and a small model needed one call (3 of 3).
- **The map is OpenFreeMap's vector tiles**, read by the stack, kept in memory and passed on from this service, and drawn in the browser by **MapLibre GL** in the theme's own colours. The library is loaded only when a map is shown; its worker is one of our own files, so the
  page's rule does not change. No fonts or icons are fetched. The credit of the map's makers is always in sight.
- **What is around is read from those same tiles**: their points of interest are parsed in Go (`mvt.go`), so a look around needs no second service and tells nobody what was looked for, only which squares of the map.
- **Photon finds a town or a name**, asked when words are sent and never while they are typed, with a position rounded to about 100 m.
- **A position comes from a press.** The browser is never asked on its own; the position is sent in a body, kept in memory for 30 minutes and never written to disk or a log. A start point and saved places are kept because the owner presses a button that says so.
- **The model is told names, kinds, distances and directions, never a coordinate**, and whether they are around the owner or around the saved start point. A map in a chat is the id of a result kept on the server for a day.
- **The same list stands beside the map**, so the board works without WebGL, by keyboard and with a screen reader.

## Consequences
- **Browsers give a location only on HTTPS or localhost.** On a plain `http://` address the button says so and links to the HTTPS guide; the start point, the search and a dropped pin work without it.
- The places are OpenStreetMap's: good for parks, museums and cafés, without opening hours, prices or ratings. The tool says so and tells the model not to state any.
- A new dependency, `maplibre-gl` (about 1 MB in a chunk of its own), and three public services' goodwill: OpenFreeMap has no contract with us. If it goes, `mapHost` and the style are the two places to change.
- What OpenFreeMap sees is the area looked at, from this server's address. The stack's page says so.

## Alternatives considered
- **OpenStreetMap's own raster tiles.** Their policy refuses heavy or proxied use, and pictures hold no places to read.
- **Overpass for the places.** Public servers answered in seconds to a minute or refused (measured), and each query tells what is looked for.
- **Leaflet.** Smaller, but it draws pictures: no theme colours, and still a second source for places.
- **A paid map or places service.** A key and an account for a local-first service, and a record of the owner's movements.
- **The world outline of ADR-0046.** Drawn from a built-in file and right for cities on a globe; it has no streets.
- **A page under Network or a card on Home.** Neither is about where the owner is; a board of its own follows ADR-0089.

## Links
- SPEC-017; learnings `places.md`; ADR-0046 (the outline map stays as it is), ADR-0089.
