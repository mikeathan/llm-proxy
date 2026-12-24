---
id: ADR-0182
title: Themes may blend two colours behind the page, and a retired preset stays valid
status: proposed
date: 2026-12-24
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0182: Themes may blend two colours behind the page, and a retired preset stays valid

## Context
The owner asked for more themes and colours, for "blended colours", and to remove what is not nice or useful (2026-12-24). The design language allowed no gradients, and every colour token is one opaque value that the contrast gate can prove.

## Decision
- **A blend is made of proven colours, never of a new kind of token.** A theme has two wash colours (`--wash-1`, `--wash-2`) that fade into its canvas from two corners, and a second accent (`--accent-blend`) that marks run into. Each is one opaque token, and all text is checked on both washes.
- **The gradients are written once**, in `style.css` (`.wash`, `--brand-line`). In a plain theme the washes are the canvas and the second accent is the first, so the same code draws a flat page.
- **The wash is a fixed layer behind the page**, so scrolling does not repaint it. Panels have no gradient of their own; in a blended theme they are half see-through (`--pane-alpha`, `.pane`), and `presets.test.ts` proves text on every mix of panel and page. What the page scrolls under (popovers, sheets, sticky bars) stays solid.
- **A preset that is no longer offered keeps its id and colours** (`RETIRED_PRESET_IDS`). It is hidden from the picker unless it is in use. Retired: Retro dark · lifted, Retro plum, Retro paper · cool, Retro sand, each close to a better one.
- **A custom theme's missing tokens are worked out from what it changes** (`theme/complete.ts`): a new brand colour blends into itself, and a new canvas has no wash of the old preset. The chart colours are moved until they read on its backgrounds, because its owner cannot edit them.
- **Eight data hues per scheme** (`--data-1` to `--data-8`) for the parts of a whole. They are not editable: they must stay apart from each other.
- **Local is a breath of green and cloud of blue** over the raised surface (`--surface-local`, `--surface-cloud`), always with a picture and words beside the tint.

## Consequences
- A new preset must give the washes, the second accent and the two tints.
- A custom theme cannot keep its preset's second accent once it changes the first, unless it sets it to a value of its own.

## Alternatives considered
- **Delete the retired presets.** A stored custom theme made from one would fail validation and be lost without a word.
- **Gradients as token values.** The contrast gate and the validator could not check them, and a custom theme could carry any CSS.
- **Gradients on panels and buttons.** Text would sit on a changing colour, and the page would get loud.

- **Solid panels over the wash, and a warm tint for local** (shipped first, 2026-12-24). The owner found it ugly: boxes covered the blend and left strips of it between them, and amber on a dark surface is brown.

## Links
- SPEC-003 2.154, 2.155; `docs/architecture/pitfalls.md` 51.
