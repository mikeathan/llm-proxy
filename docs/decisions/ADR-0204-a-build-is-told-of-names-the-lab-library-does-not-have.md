---
id: ADR-0204
title: A build is told of names the Lab library does not have
status: proposed
date: 2026-12-27
subsystems: [admin-ui, mcp]
supersedes:
superseded_by:
---

# ADR-0204: A build is told of names the Lab library does not have

## Context
`stage.size`, which does not exist, made the width of a tsunami no number, and its wave a ripple; nobody was told. `b.force` and `fx.box` used as a mesh had stopped pages before. The check of a build knew no name of the library.

## Decision
The check of an experiment holds the names used on the things of the library (`stage3d`, `stage2d`, `plot2d`, `fx.*`, the pen, `inputs`) to a list (`backend/internal/core/widgetsource/library.json`), and the builder mends a wrong one in the same build. **Only what is sure is told of**: a name the page gives itself, asks for before it uses it, or that may stand for something else is left alone. A browser test holds the list to the library, both ways.

## Consequences
- A new name of the library goes into the list, or its test fails.
- Over the 19 saved pages it found one name, the true fault above, and nothing else.
- What comes back from a call (`const crate = world.add(...)`) is not followed.

## Alternatives considered
- **Run the page on the server**: no browser there, and code a model wrote is not run on it.
- **A real type check**: a TypeScript compiler in the service for one list of names.
- **An error thrown in the frame**: it comes after the build, as a press on Fix it, and stops saved pages that work well enough.

## Links
- Plan: [`lab-improvements.md`](../PLANS/cross-cutting/lab-improvements.md); extends ADR-0188. Code: `backend/internal/core/widgetsource/library.go`; `frontend/e2e/lab-names.visual.spec.ts`.
