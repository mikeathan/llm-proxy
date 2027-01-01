---
id: ADR-0226
title: A Lab build is told of names that are declared nowhere
status: proposed
date: 2027-01-01
subsystems: [admin-ui, mcp]
supersedes:
superseded_by:
---

# ADR-0226: A Lab build is told of names that are declared nowhere

## Context
The owner's volcano island stopped with "matMatBarrel is not defined". A script stops at such a line, and what is under it never runs. The check of a build parses the script, and to a parser such a name may come from outside. ADR-0204 holds names after a dot to the library; this is about names that stand alone.

## Decision
1. **The parser says which names nothing in the script declares** (`undeclared`, `backend/internal/core/widgetsource/names/undeclared.go`): esbuild's `Define` replaces a name only where it is unbound, so scopes, hoisting and patterns are its work and not that of our text rules.
2. **What the frame has of its own is a list** (`names/globals.txt`: the browser's names and the library's), held to the real frame by `frontend/e2e/lab-names.visual.spec.ts`.
3. **Whatever may still give a name counts as giving it**: a name that is set without being declared, asked for with `typeof`, put on `window`, or used as an element's `id` or `name`. A script with `with`, `eval` or `Object.assign(window, …)` is not looked at.
4. **The builder gets it like any other fault**, with the name and its line, at most five; the owner and the trace get fixed words and the line.
5. **For experiments of the Lab only.**

## Consequences
- A slip in a name goes back to the model in the one repair a build has, before the owner sees the page.
- No false one in the saved scenes of the test fixtures, nor in 17 saved versions of the owner's (2027-01-01).
- A newer browser in the tests may bring new names: the browser test then names them, and they are added to the list.
- The line told is the first that reads the name. Where the same name is also declared in another block, that can be the wrong one of the two.
- Saved experiments are not checked again: "Fix it" in the Lab is still the way for those.

## Alternatives considered
- **Reading declarations with text rules**, as `early.go` does for one case: too many ways to declare a name.
- **Running the page and reading its error**: the frame tells of it already, but only after the build and only for lines that ran.

## Links
- SPEC-003 2.214. Extends ADR-0204. Tests: `backend/internal/core/widgetsource/names/undeclared_test.go`.
