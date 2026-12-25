---
status: partial
date: 2026-12-23
last_reviewed: 2026-12-25
related_specs: [SPEC-008, SPEC-003]
related_plans: []
evidence: Merged as d4fd1858 (#520) and live as v0.208.78; the decision is ADR-0167, what was tried is in docs/learnings/mcp.md (2026-12-23 entries).
---

# Widget builds with any model: handoff

**Status: partial.** Merged to `main` as `d4fd1858` (#520) and live (v0.208.78). The first follow-up fixes are merged as `cdc39d5a` (#521) and live (v0.208.79). The second round is merged as `af0e150b` (#522) and live (v0.208.80). The third round (below) is committed as `66ad1661` on the branch `assistant-redesign`, in one pull request with the redesigned Assistant page (ADR-0168): not merged, not deployed.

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

## Follow-up fixes (2026-12-23, #521)
- The static check sends a widget that calls `alert`, `confirm` or `prompt` back once (SPEC-008 2.46).
- It also sends a new widget back once when a control its request names is missing (ADR-0167, point 8). On the two widgets above it finds Qwen's missing text box.
- The browser eval fills the fields before it presses the buttons, and fails on a dialog the frame kept shut. It now fails LFM's widget and passes Qwen's.

## Second round (2026-12-23, #522)
From the first LFM2.5 24B run on v0.208.79 (`conv_20261223111946`): an error as the widget opened, its last box cut through, a counter nobody asked for, and a chat that asked for the same widget four times.
- The check finds a read of the empty memory (`widgetsource/memory.go`, SPEC-008 2.47), and the prompt shows the safe line.
- The frame shows what an SVG draws past its edge.
- The prompt asks for no control the request does not name, for the explanation and not only labels, and for arrows that end at a shape's edge.
- `propose_widget` answers a repeat of the widget being built as under way, not as a failure.

LFM2.5 24B with these rules, one run each, all ready on the first try and with no error in the real frame:

| Case | Build | The widget |
|---|---|---|
| diagram, before the arrow sentence | 144 s (398 s on the live service) | No counter, all three stages explained; arrowheads over two labels |
| diagram, with it | 191 s | No counter; no explanations, lines without heads, a caption over the last box |
| timer | 281 s | Copied the safe line; by its code the time runs faster and faster (`lastTimestamp` is never moved on) and the round count is never shown |

So the faults that can be checked are gone and the model's own logic and layout are still uneven. One run each does not show whether the arrow sentence helps.

## Third round (2026-12-23): how a widget looks
From the LFM2.5 24B run on v0.208.80 (`conv_20261223115156`): captions cut off, tiny, over the boxes and dark on the accent colour. ADR-0167 point 9, SPEC-008 2.48.
- The frame has a `flow` class (steps with arrows, stacked on a phone), and the prompt shows a line to copy.
- `widgetsource/drawing.go` sends back SVG text that is wider than its drawing.
- The frame measures a draft and names `cut`, `overlap`, `tiny`, `faint`; the card says so and offers *Fix how it looks* (`look` in `POST /admin/api/widgets/change`).

LFM2.5 24B, old and new builder, each widget measured at 700 and 340 px in a copy of the frame page:

| Builder | Builds | With a layout fault |
|---|---|---|
| old | 3 `captions`, 2 `diagram` | 5 of 5 |
| new | 2 `captions` | 0 of 2 |

An earlier wording of the new prompt gave one more LFM build (no named fault, but doubled arrows, since fixed) and one of Qwen3.6 35B A3B (no fault; it left out the arrows). The comparison was cut short to save
the owner's time: `diagram` and `token` with the new builder, Qwen with the final wording and any cloud model were **not run**. *Fix how it looks* was not tried with a real model.

## Fourth round (2026-12-24): both local models, all cases
Not committed; it goes with the panel fix (`weather-panel-and-around-me-handoff-2026-12-23.md`). The numbers are in `docs/learnings/mcp.md` (2026-12-24). The frame now also names a drawing that is a speck, text below its box, a line through text, see-through text and words squeezed into a column, and looks again as the owner types; a script that uses `var(--text)` as code is sent back.
`WIDGET_EVAL_CHANGE=<file.html> WIDGET_EVAL_ASK="<request>"` makes the eval change a widget, as *Fix how it looks* does.

## Fifth round (2026-12-25): code that parses and is sure to fail, and 3D
On the branch `widget-sure-faults-and-3d`, from `dc99ca32`, in a pull request: not merged, not deployed. ADR-0167 points 11 and 12, SPEC-008 2.58. Backend only; the frame, the routes and the page are unchanged. Run: `go build`, `go test ./...`, complexity, the harness check, and the
model runs in `docs/learnings/mcp.md` (2026-12-25). Not run: the browser half of the eval in the real frame (the pinned Playwright browser is not installed; the widgets were run in a plain page in Chrome instead).

## Left
1. Owner: merge the pull request and deploy, then build a widget from a chat and press *Fix how it looks* on one that needs it.
2. The eval has run on both local models; a cloud model was not run. To run it again, about 5 minutes a case on LFM2.5 and 1 on Qwen3.6:
   `WIDGET_EVAL_URL=http://127.0.0.1:<port> WIDGET_EVAL_OUT=<folder> go test ./internal/app -run TestWidgetEval -v -timeout 60m` in `backend/`, then
   `WIDGET_EVAL_DIR=<folder> npx playwright test widgets --grep eval:` in `frontend/`. `WIDGET_EVAL_ONLY=token` runs one case.
3. MiniCPM5 15B A2.5B, which the owner is trying in place of Qwen3.6 (2026-12-25): run `TestWidgetEval` and its browser half on it as in 2, beside the Qwen3.6 numbers in `docs/learnings/mcp.md`. Its first globe did not parse
   (`conv_20261225073336`); the syntax check and the line for *Fix it* are merged as `dc99ca32` (#543) and live (v0.208.101). It was run on the three 3D cases only.
4. Owner: merge the fifth round's pull request, deploy, then press *Fix it* on the globe of `conv_20261225100325`.
5. Owner to decide, each changes a contract: (a) the frame says which of a fixed list of errors it saw (a name not defined, a field read of null, a call of what is no function), as it does for looks, so *Fix it* can give the reason for what no parser
   sees; (b) the frame offers a ready function that draws a solid from points and lines, as `flow` does for steps.

## Traps
- "Ready" means the code is whole and passed the static check, not that it works: run the browser half.
