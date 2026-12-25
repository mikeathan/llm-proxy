---
id: ADR-0167
title: A build is held to what the model writes, not to one model's pace and habits
status: accepted
date: 2026-12-23
subsystems: [mcp, orchestrator, admin-ui]
supersedes:
superseded_by:
---

# ADR-0167: A build is held to what the model writes, not to one model's pace and habits

## Context
The builder of scripts and widgets (ADR-0152, ADR-0159) was tuned on one model. Another one lost a widget after 6 minutes: it had written 25,202 characters and never ended its reply
(`conv_20261223075237`). The build kept nothing, said "The model could not answer", tried no second time and left no draft. The first reading, "the model is too slow for the limit", was wrong:
the same request on the same model at the same 24.5 tokens a second finished six times out of six, in 72 to 104 seconds and 5.6 to 7.8 KB. It was a reply that ran away, for a
reason not known: it did not happen again and its text was not kept. Other models failed in other ways: thinking written as the answer, several drafts in one reply, a reply cut at the token limit, a last fence forgotten.

## Decision
One policy for both kinds of build (`core/scriptbuild/attempt.go`), which knows nothing about any model:

1. **An unfinished reply keeps its text.** `chat.Completer` returns what was written with the reason it ended (`UnfinishedError`). Code in it is used only
   when it is in a closed block and no block is open: an open one may be the real code after a quoted piece.
2. **The reply is watched as it is written** (`watch.go`). It is ended when it repeats itself exactly (4 turns, 4 KB) and when its open block is longer than may be kept. Never because a
   block is finished: some models write drafts first, and the real code up to 25 KB later.
3. **It is asked for again in other words, once**, told what was wrong (never ended, looped, only thought, held no code), asked for a smaller one, at a higher temperature. A connection that
   broke is asked the same again. A refused key, a rate limit, no model and no room are not asked again: they cannot come out differently.
4. **The clock is the last resort:** 10 minutes a call and 25 for each turn a build has the model (were 6 and 10), so a slow model that writes good code may finish.
5. **Each cause has its own sentence,** and the card says how far the reply got. The log keeps the start and the end of a reply that did not finish.
6. **A build a chat stopped goes back to the queue,** at most 3 times.
7. **A widget that failed stays as a draft** with its reason and *Try again* (this amends ADR-0163, point 3); one the owner stopped does not. A restart in the middle of a build leaves one too.
8. **A new widget has the controls its request names.** The static check looks in the code for a text box, slider, dropdown or checkbox that the request asks for; one that is not there
   is a problem like any other: asked for once more, then kept and named on the card (`widgetsource/named.go`).
9. **How a widget looks is measured, not trusted to the prompt** (added the same day, after `conv_20261223115156`). Three layers, none of which knows a model: a ready
   class for steps joined by arrows, with a line to copy, so that no model works out coordinates for sentences; a static check of text written into an SVG
   (`widgetsource/drawing.go`), with the one repair every problem gets; and the frame, which measures the drawn draft and tells fixed names (four, and since 2026-12-24 two more, for words squeezed into a column and for a drawing). The last starts nothing by
   itself: the owner sees what is wrong and presses *Fix how it looks*.
10. **A widget's script is parsed before the widget is "ready"** (added 2026-12-25, after `conv_20261225073336`: a script no browser can parse was "ready" twice). `widgetsource/script.go` joins the
   scripts as the frame does and gives them to esbuild's Go package, which parses and never runs them. A syntax error is a problem like any other: asked for once more with the line and the parser's words, then kept and
   named on the card. The owner and the log get fixed words and the line.

A reply whose model said it was done may lack its last fence; one that was cut off may not. Styles and script written in blocks of their own are joined to the widget.

## Consequences
- A build may hold the model for up to 25 minutes a turn, and has up to four turns when chats keep stopping it. The watcher makes that rare, and a chat still
  takes the model back at once.
- The owner's cancel still discards everything, even a whole widget.
- A loop whose turns differ in a number is not seen as one; the size and token limits end it.
- Point 8 reads English words and four controls. It does not see whether a widget does the right thing: made-up or wrong content still passes, and the owner judges it on the card.
- Point 9 sees text (also text below the box it is in and text with a line through it or broken into a column) and, of a canvas, only that all of it is a speck in the corner: not a layout that is merely ugly. The frame can lie about its six names; a widget with readings could say a few bits that way, only when the
  owner presses the button and only to the owner's own model, as with the error's line (ADR-0159, second amendment). A saved widget is not measured.
- Point 10 costs a dependency and about 5 MB of binary, and under 1 ms a widget. It says nothing of code that parses and then fails, or draws the wrong thing.
  The parser does not read inside a regular expression and takes `export` and `import.meta`, which the frame does not: those still reach the owner, with *Fix it* and the line.
- `TestWidgetEval` runs real models through the shipped path. It is run by hand after a change of the prompt or the policy.

## Alternatives considered
- **A longer limit alone** — a reply that never ends uses any limit up.
- **A limit from the model's measured speed** — the speed was not the cause, and the token limit already bounds the work.
- **A grammar or a prefilled reply** — only local servers take them, and neither ends a runaway inside the block.
- **The chat's own loop guard** — it counts any repeated text, and code repeats by nature: a table of rows would be stopped.
- **Asking a model whether the widget matches its request** (point 8) — another reply on every build, minutes on a slow model, and the model that left something out would be the judge.
- **Repairing by itself from what the frame saw** (point 9) — the build is over before any browser draws it, and a message from a widget's code would start work on the model.
- **A browser on the server to measure in** (point 9) — a heavy dependency to run model-written code beside the owner's data, for what the owner's own browser can tell.
- **Style rules for SVG text in the frame** (point 9) — a stylesheet beats an SVG's own `fill` and `font-size`, so they would break sound widgets.
- **A rule for each syntax error seen** (point 10) — there was one for a bare `var(--text)`; the next error was another.
- **`goja`'s parser** (point 10) — not tried: it follows the language later than esbuild, and a sound widget it cannot read would cost a second reply.
- **Settings for each model** — someone has to keep them, and the next model has none.

## Links
- [ADR-0152](ADR-0152-scripted-sources-run-as-jailed-children-and-draw-nothing.md) · [ADR-0159](ADR-0159-a-widget-is-code-a-model-wrote-run-in-a-closed-frame-that-is-given-no-data.md) · [ADR-0163](ADR-0163-a-finished-widget-is-kept-as-a-draft-until-it-is-added-or-discarded.md) · SPEC-008 2.45, 2.46, 2.48
