---
id: ADR-0224
title: What is let go in the Lab gets a little play
status: proposed
date: 2027-01-01
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0224: What is let go in the Lab gets a little play

## Context
A page builds a dam of fixed blocks that stand edge to edge, and lets some of them go (`hold(false)`) with a push. They stopped within a few centimetres, gripped by the blocks on both sides, while the water, which no longer counts a loose thing as a wall, ran through a dam that looked whole. With a gap of 0.7% they slid out.

## Decision
A thing that was made to stay and is let go is 1% smaller for the physics engine, about its own middle (`eased`, `PLAY`, `frontend/src/lab/physics/bodies.ts`). It is drawn and weighs as before. Start again makes its body anew, at its full size; held again by the page in the middle of a run (`hold(true)`) it keeps the play.

## Consequences
- In the owner's dam the breach opens and the flood carries its blocks down the valley. It holds for all pages that let fixed things go, with no change to them.
- Blocks that stand more than 1% into each other still grip.
- A thing that is let go sinks by half a percent of its height.

## Alternatives considered
- **No friction for what is let go**: it would slide for ever.
- **Loose things that hold water until they move**: with the blocks stuck there would have been no flood at all. The water still does not press on a dam by its depth: a page has to push.

## Links
- SPEC-003 2.212. Goes on from ADR-0209. Tests: `frontend/src/__TESTS__/lab/physics/letGo.test.ts`.
