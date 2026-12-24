---
id: ADR-0181
title: Routes come from one free public server, and live only in a place's Directions
status: proposed
date: 2026-12-24
subsystems: [places, admin-ui]
supersedes:
superseded_by:
---

# ADR-0181: Routes come from one free public server, and live only in a place's Directions

## Context
The owner asked for a way to find a route from a start to a destination in *Around me*, and that it must not make the board noisy: the board is for finding what is near (2026-12-24). The limits of ADR-0180 stand: nothing paid, no key, no account, no web search; the browser talks to this service only.

## Decision
- **Walking, cycling and driving routes come from FOSSGIS's OSRM server** (`routing.openstreetmap.de`), through the guarded fetch. Its [terms](https://routing.openstreetmap.de/about.html) ask for one request a second at most, no heavy use, a valid User-Agent, the credit and a link to mend the map; the stack and the page keep them.
- **The way in is *Directions* in a place's details, in the panel of a dropped pin, and one button on the board** (the last two added the same day: the owner pressed points on the map and found no directions, and wanted a way from address to address). The route view takes the place of that panel. Closing it puts the map back. Nothing else on the resting board mentions routes; both ends and everything about the way stay in the view.
- **Both ends are sent rounded to four decimals** (about 10 m). The 100 m used for the name search would start a route in the wrong street. The page says so where the route is shown.
- **The server keeps no route.** A kept start would outlive the promise that a position is forgotten.
- **A time is never shown without what it leaves out**: there is no live traffic.

## Consequences
- This is the first service that gets a position this exact, and it logs requests. It gets it only on a press.
- One more public service's goodwill, with no promise that it is up. Its address is one constant in `directions.go`.
- The guarded fetch does not say why a request failed, so "no route" and "too busy" are one message.

## Alternatives considered
- **Public transport from Transitous.** Free and without a key, and open only to open-source projects that are not commercial. Its [terms](https://transitous.org/api/) ask for a way to contact the user of the service in every request. That is personal data only the owner can decide to send, so it was left out.
- **FOSSGIS's Valhalla.** Free too, but published apps are [asked](https://github.com/valhalla/valhalla) to announce themselves and send a header of their own, which the fetch port cannot. It would add nothing the three ways of travelling need.
- **Commercial route services.** Accounts, keys and allowances; ruled out by the owner. The only source found for live traffic.
- **A route engine on this computer.** Gigabytes of memory for a country, for a few routes a week.
- **A Directions button in every row of the list and of the saved places.** Noise on a page with another purpose. A saved place has the button in its details, and any point can be typed or pressed once the view is open.
- **Other ways beside the best one, and an assistant tool.** More to read on a small map, and no room left for tool texts (learnings).

## Links
- SPEC-017 1.4; ADR-0178; ADR-0180; learnings `places.md`.
