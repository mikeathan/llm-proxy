---
id: ADR-0185
title: A theme is a place or a material, and its values are worked out from a few colours
status: proposed
date: 2026-12-24
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0185: A theme is a place or a material, and its values are worked out from a few colours

## Context
The owner found the Appearance page ugly on a phone and on a desktop, chose "Studio" of three drawn directions, and asked to "revisit the current template colour themes as well, improvise, surprise me" (2026-12-24). The dark themes were near blacks that differed by a tint, the blends could hardly be seen, and the light themes were pale copies of each other.

## Decision
- **Each theme has a page with a real colour, the ink that belongs on it and one accent that surprises.** New: Blueprint, Phosphor, Hothouse, Claret, Fig (dark), Riso, Butter, Pool (light), Neon (blended). Aurora, Dusk, Ember, Abyss, Dawn, Lagoon and Sage keep their ids and get stronger pages.
- **The other values are worked out from those few colours.** Panels are a lighter shade of the page. Text, state and chart colours are moved toward white or black until they read on every background. The result is written into `tokens.css`, where the contrast gate proves it: 27 themes, 183 pairs each.
- **Retired:** Retro midnight (Blueprint is its better) and Retro forest (Hothouse), under ADR-0182: valid, hidden unless in use.
- **The quiet ones stay as they were:** Retro dark, its soft default, Retro paper, Slate and Porcelain. Nobody's default changes.
- **The page is one large sample beside the choices**, with the owner's own themes as a fourth kind among them. The editor takes the page's place and starts with six colours in plain words; all 38 are under *All*, with their code names.

## Consequences
- A custom theme made from one of the seven redrawn themes shows the new values where it set none.
- A new theme starts from a page, a text and an accent colour. It must pass the gate and `newsroom-briefs.visual.spec.ts`, which checks that no two themes share a night sky.

## Alternatives considered
- **Gallery** (a small drawing of the app for every theme, all on one page): long on a phone, and the drawings are too small to judge by.
- **Day and night** (a theme for each half of the day): a new function on a page that needed less; it can still be added to this one.
- **New ids for the redrawn seven**, the old ones retired: 34 themes to keep valid, for themes that were a day old.

## Links
- SPEC-003 2.157 (section 7); ADR-0182.
