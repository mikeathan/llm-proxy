---
id: ADR-0213
title: The Lab acts on what a page built, and what happens leaves its mark
status: accepted
date: 2026-12-30
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0213: The Lab acts on what a page built, and what happens leaves its mark

## Context
The owner asked for realistic physics in every scene (2026-12-30): a flood vanished and left nothing, a house a page built stood in waves that hit it, fire stopped, snow and rain did not show on the ground, blasts looked fake after the first second, and the camera shake was badly timed ("either we do it right or not at all"). Pages are written by a model and most of them never ask for damage.

## Decision
1. **The library acts on plain meshes without being asked.** What looks like a building (a group of four or more meshes, 2 to 16 m high, standing on the ground) is worn down by running water and thrown apart by a great blast (`lab/events/ruin.ts`). Rocks, towers, what floats and what `fx.world` moves are left alone. No page needs Rapier for it. Houses grouped under a wider group are found inside it; all that stand share the rubble budget, and a house with no room left for a piece stays up rather than vanish. A burning thing of the world lights the land only when it is large (1.5 m from its middle), so a campfire stays a campfire.
2. **What happened stays visible**: mud where water stood, snow that lies, black ground where fire passed. Nothing takes itself away to end an event.
3. **The land owns fire** (`lab/land/wildfire.ts`): one grid over the land, so that any page with `fx.land` gets a fire that spreads by itself.
4. **No camera shake.** ADR-0210's jolt is removed.
5. **A blast is a gradient, not a disc.** `city.hit` takes the force at each distance (`lab/events/strike.ts`), where two calls with fixed forces drew a sharp circle: all flat inside, all whole outside. The front that is drawn is timed by what is seen, not by the reach of the harm, or a large meteor's crossed the city in a tenth of a second.

## Consequences
- A page that builds a decorative group of that size by the water will see it broken. One mesh, or a part with `userData.backdrop`, is left alone.
- A saved page that writes its own fire, weather or ending still does so: the library cannot change what a page scripted.
- Saved scenes change in how they look without being rebuilt.

## Alternatives considered
- **Everything through `fx.world`**: a rigid body for every house costs 4.4 MB of engine and frames, and saved pages do not ask for it.
- **Ask pages to write the damage**: they did not, in the scenes the owner saw.

## Links
- Extends ADR-0193 and ADR-0209; replaces the jolt of ADR-0210.
