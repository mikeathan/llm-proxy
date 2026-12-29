---
title: "Handoff: the Lab on a wide screen, and holding the view"
status: partial
created: 2026-12-29
last_updated: 2026-12-29
specs: [SPEC-003]
subsystems: [admin-ui]
---

# Handoff: the Lab on a wide screen, and holding the view

**Branch:** `claude/lab-wide-screen-and-hold`, pushed with a pull request against `main`; not merged. **Built:** ADR-0212 (proposed), SPEC-003 2.188.

**Checks run:** `npm run build`, `npm test` (6365), `go build ./...`, the `widgetsource` tests, complexity, harness, and the Lab's browser tests
(131 passed, the one failure was a press in a test that came too early; fixed and passed three times at each size). The full `test:visual` ran before the last fixes:
three failures, two of them Lab tests that pass alone, and `dashboard.visual` "a much taller card", which fails on a clean `main` too.

**Left**
1. The owner: look at it on the desktop and the phone, then merge the pull request and approve ADR-0212.
2. Not tried: a real graphics card, Safari, a real phone, the compare view with the inputs over both pictures.
3. If wanted: Hold remembered between experiments (ADR-0212, alternatives).

**Trap:** a test on a wide screen waits for the scroll to the experiment (`openStill`, `frontend/e2e/support/lab.ts`).
