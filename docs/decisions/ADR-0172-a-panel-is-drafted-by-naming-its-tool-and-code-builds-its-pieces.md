---
id: ADR-0172
title: A panel is drafted by naming its tool, and code builds its pieces
status: accepted
date: 2026-12-23
subsystems: [mcp, agent-loop]
supersedes:
superseded_by:
---

# ADR-0172: A panel is drafted by naming its tool, and code builds its pieces

## Context
"Make a dashboard panel with today's weather", the capability list's own example, failed twice in one day on LFM2.5 24B (`conv_20261223134018`, `conv_20261223150830`), the second time after a fix.
In the journal of December that model's `propose_panel` calls succeeded 4 times in 16; deepseek-v4.1-flash's 14 in 20. The causes differed each time (a list for a label, no title, no tool, readings typed in
place of paths, wrong paths) and each fix made one refusal clearer. The common cause is the task: the model had to write a nested program (kinds, titles, tools, paths into an answer) with no fault in it.
Our own words added to it: the schema and one refusal left the weather out of what a panel can read, and faults were told one at a time.

## Decision
- **`propose_panel`, and each panel of `propose_board`, may be a title and a `tool`** (with `args`, and `show` for only some keys). `panels.Compose` reads the tool once and builds the pieces from the answer's
  own keys: one for each value, a table for each list. The weather, whose answer is fixed, has a fixed set of pieces (`weatherPieces`). A piece that names a tool and nothing of its answer is built the same way.
- **A `show` that names nothing of the answer shows all of it, and the result says so.** Small models put piece kinds there (`["text","table"]`); refusing it ended 2 of 9 evaluated chats with no card.
- **What was left out and is certain is filled in**: a title from the label or the path, the columns of a table from its rows. A tool that no part of the draft names is never guessed.
- **A panel without a title is named by its first piece or its tool**; a change to a saved panel keeps the saved title. An empty panel in a board is dropped.
- **Two tools in one panel share its 8 pieces**, each giving its first ones in turn, and the result says how many were left out.
- **Every refusal says all the faults and ends with the simple call**, with the names of the tools there are.
- **A drafting tool is judged with a real model**, not by replaying one chat's calls: `TestPanelEval` (`stacks/agents/panel_eval_test.go`) runs recorded chat conditions through the shipped tool, by hand.

## Consequences
- What may be read is checked before the read (`toolProblem`); the built draft then passes every check a hand-written one does. The owner still adds it.
- The pieces show what the answer has, in a plain order. A special layout is still written by hand, or changed on the Panels page.
- Widgets and scripts still need code from the model; ADR-0167 covers those.

## Alternatives considered
- **Better refusals only.** Done twice on 2026-12-23; the next call of a model is never the recorded one.
- **Force the schema with a grammar.** Only local servers take one, and it gives a well-formed call with wrong paths.
- **Require a larger model for building.** The owner runs small ones, and deepseek failed 6 in 20 too.
- **Guess the tool from the chat's last read.** It could show other data than the owner asked for.

## Links
- SPEC-008 2.50 · [ADR-0118](ADR-0118-a-dashboard-panel-may-read-the-weather-through-the-weather-port-and-a-refusal-names-what-a-panel-can-read.md) · [ADR-0167](ADR-0167-a-build-is-held-to-what-the-model-writes-not-to-one-models-pace.md) · [ADR-0170](ADR-0170-the-tool-failure-limit-falls-on-the-tool-that-fails.md)
