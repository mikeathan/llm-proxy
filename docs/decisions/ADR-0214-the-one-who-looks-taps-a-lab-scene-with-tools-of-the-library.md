---
id: ADR-0214
title: The one who looks taps a Lab scene with tools of the library
status: accepted
date: 2026-12-30
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0214: The one who looks taps a Lab scene with tools of the library

## Context
The owner asked to tap on something in a scene and see how it behaves (2026-12-30). A flat picture already had `flat.onPress`; a 3D one had no supported way. Saved pages are written by a model and ask for nothing of the kind.

## Decision
1. **The library has the tools** (Push, Break, Burn), so that every saved scene takes them without a rebuild.
2. **A tap acts on what is there.** No preset objects are dropped into a scene. Where nothing can come of it, a line says so.
3. **A tool is chosen first.** Without one a press is the camera's and the page's, as before.
4. **A tap that did something starts time**, or a still scene would show nothing of it.

## Consequences
- What a page moves along its own path cannot be pushed; it can be broken.
- A page's own click handlers still hear the tap.

## Alternatives considered
- **`stage.onPress` for pages**: richer, but no saved scene gains it. It may follow and can use the same tap (`lab/touch/tap.ts`).
- **A tap that always does one thing**: pushing, breaking and burning are not to be guessed from a press.
- **Grabbing and throwing**: the camera would have to pause while a thing is held; left for later.

## Links
- Builds on ADR-0193 and ADR-0213.
