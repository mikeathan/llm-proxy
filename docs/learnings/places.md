---
subsystem: places
last_updated: 2026-12-23
---

# Learnings — Places (SPEC-017)

What was tried and what happened. Read before proposing an approach in this area; add a line when a run,
eval, audit or merged phase teaches something (newest last within each section). Format and rules:
[`README.md`](README.md).

## Dead ends — do not retry without new evidence

- 2026-12-23: **Overpass for places around a point.** The public servers took seconds to a minute or refused; the tiles that draw the map already hold the places (zoom 14, layer `poi`) and answered in 0 to 5 s for Paris, Llanberis, Stonehenge and Shibuya.
- 2026-12-23: **OpenStreetMap's own raster tiles through a proxy.** Their tile policy does not allow it, and a picture has no places to read.

## Root causes and fixes that held

- 2026-12-23: **MapLibre's CSS sets `position: relative` on the element it is given**, which beat our `absolute inset-0` and left the map without height: markers fine, streets blank, no error. The element sits in a box that has the size (`PlacesMap.vue`), and the browser spec measures the canvas.
- 2026-12-23: **the map's names need no font files**: with no `glyphs` in the style MapLibre draws text with the browser's own font, so nothing more is fetched.
- 2026-12-23: **a grid without `minmax(0, 1fr)` is as wide as its widest child on a phone.** The pin's form pushed the board off the right edge while `scrollWidth` showed nothing, because the page clips sideways. Measure the control's own box, not only the page.
- 2026-12-23 (LFM2.5 24B, 3 runs of "What's interesting around me?"): one call and a right list each time. It called the start point "your current spot", so the tool now says that the place is the saved one and not where the owner is.
- 2026-12-23: **`http://<host>.local` is not a secure context**, so the browser never gives a position there; only HTTPS and localhost work. It is said before the browser is asked.
