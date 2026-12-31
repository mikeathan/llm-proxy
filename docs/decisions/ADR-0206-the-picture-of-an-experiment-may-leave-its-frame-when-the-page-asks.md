---
id: ADR-0206
title: The picture of an experiment may leave its frame when the page asks
status: accepted
date: 2026-12-27
subsystems: [admin-ui, mcp]
supersedes:
superseded_by:
---

# ADR-0206: The picture of an experiment may leave its frame when the page asks

## Context
The list of the Lab was words only, two versions could not be looked at together, and the model never saw what it drew: most faults of a build are only seen in the picture. ADR-0159 lets nothing out of the frame that carries data. The owner agreed on 2026-12-27 (decision D1 of the plan), for the Lab only.

## Decision
1. **The frame of an experiment hands over its picture only as the answer to a number our page asked with.** A widget's frame is never asked.
2. **What comes is read as untrusted**: only a data address of a PNG, JPEG or WebP under a limit. The server reads it as points and writes a JPEG of its own, at most 640 pixels on a side for the list. So nothing but a picture is kept, beside its version, and it goes when the version goes.
3. **To a model it goes at the owner's press only** (E4 of the Lab's plan): a switch beside the change, off each time, which sends what is seen now with that one change. A second try of the same build goes without it.
4. **It is held in memory for that one call** and is in no log and no record; the version says that it was made "with its picture".
5. **A model that takes no pictures is said to be the reason**, in words of ours, and nothing is changed.

## Consequences
- A picture for the list is taken by itself, in the owner's browser, a moment after an experiment opens. It leaves the browser only for our own server.
- With a cloud model the picture goes to that provider. An experiment is given none of the owner's data; what the owner typed into it can be seen in the picture.
- An experiment that draws on no canvas has no picture.

## Alternatives considered
- **Pictures made on the server**: it has no browser and no graphics card.
- **The picture sent with every change**: it costs tokens each time, and nothing goes back to a model by itself.

## Links
- Plan: [`lab-improvements.md`](../PLANS/cross-cutting/lab-improvements.md); extends ADR-0188. Amends ADR-0159 for the Lab. Code: `frontend/src/lab/stage/picture.ts`, `frontend/src/composables/lab/useLabPicture.ts`, `backend/internal/core/lab/picture.go`, `backend/internal/app/stack_model.go`.
