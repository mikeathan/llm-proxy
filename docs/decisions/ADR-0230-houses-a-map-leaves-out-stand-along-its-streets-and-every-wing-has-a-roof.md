---
id: ADR-0230
title: Houses a map leaves out stand along its streets, and every wing has a roof
status: proposed
date: 2027-01-02
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0230: Houses a map leaves out stand along its streets, and every wing has a roof

## Context
A map often draws every lane of a village and few of its houses. L, T and U-shaped houses had flat roofs. Made-up suburbs were one house repeated on a grid.

## Decision
1. **Where the map says people live and shows no houses, plots are laid off along its streets** (`homesOf`, `frontend/src/utils/lab/cityHomes.ts`): each street has its kind of house and its line of fronts. Near houses the map knows, none is added.
2. **Each wing of a house with square corners has its own ridge** (`frontend/src/lab/city/homes/wings.ts`).
3. **In a made-up suburb half of the small cross streets and a tenth of the others are left out**, and plots differ in front, width, wing, garage and drive (`homes/plot.ts`). All of it goes by place and takes no number from the draw, so a saved town keeps the streets that are left.

## Consequences
- Saved scenes with a made-up city of style `low` look different: some streets and houses are gone. Towers and old towns keep every house, street and park: their plans were compared with those from before, for four seeds each, with and without a river. The made-up suburbs round any of them stand on the same streets, but their fronts are no longer in one line and their houses differ in width.
- Added houses are a guess. They are not marked as such in the picture.

## Alternatives considered
- **A new layout for made-up towns from a field of directions** ([Chen 2008](https://www.sci.utah.edu/~chengu/street_sig08/street_project.htm)): every saved city would be another one.

## Links
- SPEC-003 2.217. Extends ADR-0192 and ADR-0228 (which left such places empty). [Plan](../PLANS/cross-cutting/lab-land-and-cities-handoff-2027-01-02.md).
