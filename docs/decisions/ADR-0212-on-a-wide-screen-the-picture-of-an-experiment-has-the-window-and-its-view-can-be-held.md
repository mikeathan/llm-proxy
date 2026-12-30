---
id: ADR-0212
title: On a wide screen the picture of an experiment has the window, and its view can be held
status: proposed
date: 2026-12-29
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0212: On a wide screen the picture of an experiment has the window, and its view can be held

## Context
The owner, on a desktop: the inputs took a column beside the picture, and what an experiment writes under its picture made the frame taller than the window, so the player lay over it. The phone, where the picture has the screen, was good. The camera also moved by itself at an event, which is in the way of looking from a place of one's own.

## Decision
1. **From 1024 px** the inputs lie over the picture and can be folded away (as on the full screen), the picture is as high as the window leaves it beside the player, and the page scrolls to the experiment's name once, when a stage first speaks. Amends ADR-0200 decision 1.
2. **A caption and figures the grown picture hides** (`lab/page/phoneRoom.ts`, as on a phone) are handed to the page as `lab-figures`, lines of plain text, at most 40, and written under the player. A phone's page does not show them. On a wide screen a page with more than 900 characters under its picture, or with several pictures, keeps them where they are and its picture is not grown.
3. **Hold** in the view tools: while on, `stage.fly`, `follow` and `fit` do nothing, a strike neither flies nor shakes, Start again keeps the view, and whatever the page does to the camera in a step, in what runs for an input, or in `onRestart` is undone after it (`lab/camera/hold.ts`). A page's own timers, animation loops and buttons are not covered. The owner's drags, keys and view buttons work as before. Off when an experiment is opened.

4. **Nothing of the page's lies over the picture unasked** (the owner, the same day): the inputs of 1 are closed until the player's Controls button is pressed, and are see-through when open. An experiment with no player keeps a small button on the picture.
5. **Space plays and pauses**, and **the list folds** to a rail from 1024 px. The frame listens for Space itself, since keys pressed in it never reach the page, and puts its listener on after the page's own, so that an experiment that takes Space keeps it. A button that was clicked gives Space to the player; one reached by the keyboard is pressed.

## Consequences
- An experiment that listens for Space and does not call `preventDefault` also plays or pauses.
- The view tools the library draws in the frame still lie over the picture.
- The hidden words are not seen on the full screen of a wide screen, as they already were not on a phone's.
- Hold lasts as long as the frame: an experiment made afresh starts with it off.
- Below 1024 px and from 640 px nothing changed.

## Alternatives considered
- **The figures in the column beside the picture**: keeps the column the owner asked to be rid of.
- **Only a shorter picture, so that the text fits**: less picture, which was the complaint.
- **Hold as a switch of the page, remembered**: more wiring, and the frame has no storage; to be done if holding it anew each time is in the way.

## Links
- Amends ADR-0200; extends ADR-0199. Code: `frontend/src/lab/{phoneRoom,hold,stage}.ts`, `frontend/src/components/lab/{LabFrame,LabInputs}.vue`, `frontend/src/composables/lab/usePictureMost.ts`.
