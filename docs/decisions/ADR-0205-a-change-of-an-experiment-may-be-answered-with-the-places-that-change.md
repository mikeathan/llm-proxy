---
id: ADR-0205
title: A change of an experiment may be answered with the places that change
status: proposed
date: 2026-12-27
subsystems: [admin-ui, mcp]
supersedes:
superseded_by:
---

# ADR-0205: A change of an experiment may be answered with the places that change

## Context
A change always wrote the whole page again. "Make the starting speed a lot slower" cost minutes, and lost things on the way that nobody asked to change. One experiment took 172,000 of the 308,000 output tokens counted for its model.

## Decision
1. **The model may answer a change or a repair with edits** when they are less than half of the page: the lines as they are, and the lines in their place.
2. **An edit is taken only when its old lines stand in the page exactly once, to the letter.** There is no guessing at what was meant.
3. **An answer that does not fit is asked for once more, as the whole page.** The edits of an answer that was cut off are not taken.
4. **Experiments only.** Scripts and widgets are short.

## Consequences
- Lines the change does not name stay the same, byte for byte.
- A misfit costs one more question. How often that happens with the owner's models is not known yet.

## Alternatives considered
- **A diff with line numbers**: models count lines badly.
- **A nearest match**: it can change the wrong place, and nobody would be told.

## Links
- Plan: [`lab-improvements.md`](../PLANS/cross-cutting/lab-improvements.md); extends ADR-0188. Code: `backend/internal/core/widgetsource/edits.go`, `backend/internal/core/scriptbuild/attempt.go`.
