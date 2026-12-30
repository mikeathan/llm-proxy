---
id: ADR-0198
title: What goes off in the Lab is one effect, given by the height it reaches
status: proposed
date: 2026-12-27
subsystems: [admin-ui, mcp]
supersedes:
superseded_by:
---

# ADR-0198: What goes off in the Lab is one effect, given by the height it reaches

## Context
The owner had the volcano built again with the rules of ADR-0197 and found no eruption, "just few smokes" (2026-12-27; `docs/learnings/admin-ui.md`). The page did have bursts, but nobody could see them. The library had only puffs, sparks and the short ground puff of `world.blast`, so the model made an eruption of those with speeds it guessed. The owner asked for work that serves any scene.

## Decision
We will add `fx.burst`, one effect for whatever is thrown out with force: an eruption, an explosion, a geyser, soil from an impact.

1. **A page gives the height it reaches**, and no speeds. Speeds, sizes and counts follow from it. Nothing takes longer than 2.6 seconds to its top, however large the scene says it is.
2. **It has stages**: a flash that lights what is round it, burning gas, hundreds of pieces in arcs that land and cool, and a cloud in several jets that follows a moment later, so that it does not hide the fire.
3. **It goes off by itself** with uneven pauses and strengths (`every`), or when it is asked to (`go`). The first comes at once.
4. **`world.blast` draws with it**, so the library has one explosion.
5. **Its pieces are not things of `fx.world`.** Hundreds at a time are too much for that, and nobody follows a single one.

## Consequences
- Saved scenes with `world.blast` get the new explosion without being built again. One that made its eruption by hand has to be built again.
- Its pieces go through houses and things, and push nothing; `world.blast` does that. They set nothing alight.
- Puffs that fall (spray, sparks) now fall by the gravity of the scene's world, where it has one and the page names none.

## Alternatives considered
- **Only better rules for the builder**: it had them, wrote bursts, and could not see that they were too small.
- **A volcano of its own in the library**: the same work for one kind of scene.
- **Pieces as things of `fx.world`**: true hits, but some forty at a time and not four hundred.

## Links
- Extends ADR-0188, ADR-0193 and ADR-0197. Code: `frontend/src/lab/burst/burst.ts`, `frontend/src/lab/burst/`.
