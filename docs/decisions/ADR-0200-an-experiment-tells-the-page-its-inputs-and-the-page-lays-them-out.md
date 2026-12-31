---
id: ADR-0200
title: An experiment tells the page its inputs, and the page lays them out
status: accepted
date: 2026-12-27
subsystems: [admin-ui, mcp]
supersedes:
superseded_by:
---

# ADR-0200: An experiment tells the page its inputs, and the page lays them out

## Context
Each page of the Lab built its own sliders, in its own way, under a tall picture: at 1440 × 900 they were below the fold, away from what they change. ADR-0188 had turned down telling the page the values of the inputs. The owner agreed to it on 2026-12-27 (decision D2 of the plan).

## Decision
1. **`inputs.slider`, `choice`, `switch` and `button`** say what an experiment has. Our page lays them out beside the picture where there is room and under it where there is none, over it on the full screen, with one Reset.
2. **What the frame says is read as untrusted**: at most 24 inputs, 12 options each, words cut to 60 characters and shown as text, numbers that are numbers (`frontend/src/domain/labMessages.ts`). Only the window of our own frame is listened to.
3. **What the page says back is small**: an input was moved, all go back, how much room the picture has. An input is moved by the owner's hand only.
4. **For the Lab only.** A widget may hold the owner's readings, so its frame is not listened to for any of this.

## Consequences
- Saved experiments keep their own inputs where they are, until they are built again.
- The names and values of the inputs leave the closed frame. An experiment is given none of the owner's data, so they hold none.

- The inputs part of the library goes in for any mention of `inputs`. Matching only `inputs.slider(` and its like left a page that used another name without inputs and without an error (2026-12-27).

## Alternatives considered
- **Laid out by the library inside the frame**: no message needed, but picture and inputs then share the size of the frame.
- **Better rules for the builder**: it had them, and each page still came out differently.

## Links
- Plan: [`lab-improvements.md`](../PLANS/cross-cutting/lab-improvements.md); extends ADR-0188. Amends ADR-0159 for the Lab. Code: `frontend/src/lab/page/inputs.ts`, `frontend/src/components/lab/LabInputs.vue`.
