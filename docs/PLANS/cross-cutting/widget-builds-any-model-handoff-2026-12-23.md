---
status: partial
date: 2026-12-23
last_reviewed: 2026-12-23
related_specs: [SPEC-008, SPEC-003]
related_plans: []
evidence: Merged as d4fd1858 (#520) and live as v0.208.78; the decision is ADR-0167, what was tried is in docs/learnings/mcp.md (2026-12-23 entries).
---

# Widget builds with any model: handoff

**Status: partial.** Merged to `main` as `d4fd1858` (#520) and live (v0.208.78). Three follow-up fixes (below) are on branch `widget-request-check`, not merged and not deployed.

## Built
ADR-0167: one attempt policy for scripts and widgets, kept failures with *Try again*, own reasons, builds queued again after a chat.

## Checked with a real model
- Nemotron Cascade 3 30B, the request that had failed: ready in 90 s on the CPU, first try, 5.3 KB; it ran in the real frame on both screen sizes with no error.
- LFM2.5 24B, the same request, before the merge: no result. It had written 7,461 tokens when the check was stopped after 7 minutes.
- On the live service, "build a widget to show how the llm tokeniser, embeddings work and the transformers", both ready on the first try:

| Model | Chat | Build | Reply / code | The widget |
|---|---|---|---|---|
| Qwen3.6 35B A3B (`conv_20261223101015`) | 56 s | 76 s | 10.1 KB / 10.1 KB | Works, added by the owner. Lacks the text box its request named; token IDs are only places in the sentence |
| LFM2.5 24B (`conv_20261223101646`) | 2 min 18 s | 5 min 3 s | 42.5 KB / 6.3 KB | Not usable: *Run* answers only through `alert()`, which the frame drops; random numbers, a timer nobody asked for |

  The build policy did its part with both: LFM's code was found after some 36 KB of thinking written as answer.
- No other model was run. The other failures are covered by a fake model server only (`backend/internal/app/script_build_call_test.go`).

## Follow-up fixes (2026-12-23, branch `widget-request-check`)
- The static check sends a widget that calls `alert`, `confirm` or `prompt` back once (SPEC-008 2.46).
- It also sends a new widget back once when a control its request names is missing (ADR-0167, point 8). On the two widgets above it finds Qwen's missing text box.
- The browser eval fills the fields before it presses the buttons, and fails on a dialog the frame kept shut. It now fails LFM's widget and passes Qwen's.

## Left
1. Owner: merge and deploy the follow-up fixes, then build a widget. No model has been run with the new rules yet; whether a second try puts it right is not known.
2. When the graphics card is free (the hourly newsroom job keeps a model loaded: the idle time is 2 hours), run the eval for each model, about 5 minutes each:
   `WIDGET_EVAL_URL=http://127.0.0.1:<port> WIDGET_EVAL_OUT=<folder> go test ./internal/app -run TestWidgetEval -v -timeout 60m` in `backend/`, then
   `WIDGET_EVAL_DIR=<folder> npx playwright test widgets --grep eval:` in `frontend/`. `WIDGET_EVAL_ONLY=token` runs one case.

## Traps
- "Ready" means the code is whole and passed the static check, not that it works: run the browser half.
