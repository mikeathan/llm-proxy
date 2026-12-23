---
status: partial
date: 2026-12-23
last_reviewed: 2026-12-23
related_specs: [SPEC-008, SPEC-003]
related_plans: []
evidence: Branch widget-builds-any-model; the decision is ADR-0167, what was tried is in docs/learnings/mcp.md (2026-12-23 entries).
---

# Widget builds with any model: handoff

**Status: partial.** Branch `widget-builds-any-model` on `main` (`0c76457b`), pushed with its pull request. The code is complete; the check with real models is not.

## Built
ADR-0167: one attempt policy for scripts and widgets, kept failures with *Try again*, own reasons, builds queued again after a chat.

## Checked with a real model
- Nemotron Cascade 3 30B, the request that had failed: ready in 90 s on the CPU, first try, 5.3 KB; it ran in the real frame on both screen sizes with no error.
- LFM2.5 24B, the same request: **no result.** It had written 7,461 tokens when the check was stopped after 7 minutes.
- No other model was run. The other failures are covered by a fake model server only (`backend/internal/app/script_build_call_test.go`).

## Left
1. Owner: update the live service and build a widget with the models in use. A failed one says why on its card; the log line `widget build reply` has the reply's start and end.
2. When the graphics card is free (the hourly newsroom job keeps a model loaded: the idle time is 2 hours), run the eval for each model, about 5 minutes each:
   `WIDGET_EVAL_URL=http://127.0.0.1:<port> WIDGET_EVAL_OUT=<folder> go test ./internal/app -run TestWidgetEval -v -timeout 60m` in `backend/`, then
   `WIDGET_EVAL_DIR=<folder> npx playwright test widgets --grep eval:` in `frontend/`. `WIDGET_EVAL_ONLY=token` runs one case.
3. Owner: accept or refuse ADR-0167.

## Traps
- "Ready" means the code is whole and passed the static check, not that it works: run the browser half.
