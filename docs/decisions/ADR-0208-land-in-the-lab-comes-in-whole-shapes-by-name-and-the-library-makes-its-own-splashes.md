---
id: ADR-0208
title: Land in the Lab comes in whole shapes by name, and the library makes its own splashes
status: proposed
date: 2026-12-28
subsystems: [admin-ui, mcp]
supersedes:
superseded_by:
---

# ADR-0208: Land in the Lab comes in whole shapes by name, and the library makes its own splashes

## Context
On 2026-12-28 the owner reported that every island was a tiny round one, and that things falling into water looked and moved wrongly. Read from the saved experiments: the pages had written the land themselves as a round falloff, about 55 to 200 m across, and faked a splash with a few puffs. `fx.land` offered only a height function, the prompt's rule on how long a wave takes pushed seas small, and `fx.water` with waves did not answer a falling thing at all. Drag was that of a box for every shape.

## Decision
We will offer whole shapes of land by name (`form`), worked out in shares of the square so that they fill it, and teach a build to use them at real size instead of writing its own. A height function stays for anything else. The splash is the library's: `fx.world` tells the water where something came in, and the water draws the crown, jet and rings. Drag goes by the shape of the thing.

The owner asked on the same day for settings: the forms take a few numbers, inland forms were added, and forests and rocks are placed as patches. Every default keeps the picture as it was.

## Consequences
- A form that is high at its edge must say its height everywhere (`endless`): the land beyond repeats the edge, which drew mountains out into bars.
- A new form is code in `frontend/src/lab/land/forms.ts`, a line in the prompt, and a test.
- The shapes are fixed families: a seed varies them, a request cannot move a single bay.
- The islands drawn on the horizon are mostly lost in the haze from a low camera.
- At a corner of a coast's square the sea beyond can leave a notch a few pixels wide, as it holds the depth of the edge.
- Saved experiments get splashes and drag; their islands change only when built again.

## Alternatives considered
- **Only better words in the prompt**: a model's own height function came out a disc each time.
- **Splashes written by the page with `fx.particles`**: that is what looked fake.

## Links
- SPEC-003 2.184.
