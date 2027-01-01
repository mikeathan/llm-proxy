---
id: ADR-0220
title: Foam in the Lab comes from a wave that comes on, and not from a place
status: proposed
date: 2027-01-01
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0220: Foam in the Lab comes from a wave that comes on, and not from a place

## Context
The owner (2027-01-01): "when I hit the land it gets all foamy and certain patches get foamy or stop being foamy", then "make it realistic", and that it should go by the surface so that it suits any environment. In the saved tsunami scene (squares of 63 m) over 99% of the breaking foam round the coast came from the white
crest of ADR-0219 (3). That rule asked only for water 1.5 m over the still sea, a slope, and water pressed together at all. All water that a tsunami has lifted passes the first two as it slops about, and the third is a yes or no: whole squares went from nothing to 80% white and back.

## Decision
1. **A wave has to come on** (`comesOn`, `frontend/src/lab/water/surf.ts`). In a wave that travels the surface rises as fast as its slope goes by, and the water runs down that slope. The lesser of the two counts, so it grows from nothing. Water that slops against something has the one without the other.
2. **A wave breaks by its height for the depth**: from 0.4 of the still water's depth, and wholly at 0.9, round McCowan's 0.78. This needs no fine grid, which the speed of the rise does. The white crest over a deep sea (ADR-0219, 3) stays, for waves that come on.
3. **The ground tears running water up** by what Manning's rule takes from it (`tornUp`), with the roughness that already slows it (`cover.ts`).
4. **Foam is a rate**: it grows in the time a wave takes to cross a cell, at most 0.35 s, is spread over the cells round it, and 84% of it is left after a second.
5. **Spray is thrown by what is being churned now**, not by foam that is left over, and is strewn past the sides of its cell.

## Consequences
- Saved experiments get it without being built again.
- Jumps of the foam from one picture to the next fell to none (the old rules gave 49 to 432 in each place but the wall in the sea, which had none) over an island, a beach, a wall in the sea, houses and a hillside, and the island and the beach at a second scale (`__TESTS__/lab/water/foam.test.ts`).
- The numbers for where rapids begin and how long foam lasts are chosen by eye within the range of real ones. No measured foam was compared.

## Alternatives considered
- **Fading the crest out near the coast**: ties the rule to a place, and walls, houses and hillsides blinked as well.
- **The crest rule taken out**: no blinking, but 5 white squares at the coast instead of 79, and no wave to be seen from afar.
- **Spreading foam without thinning what makes it**: a beach and a hillside swung more again (2.1 and 2.4 times a place against 1.2 and 1.5).
- **One time to grow for every scene**: in a pool the front was gone before it was white.

## Links
- SPEC-003 2.209. Amends ADR-0219 (3).
