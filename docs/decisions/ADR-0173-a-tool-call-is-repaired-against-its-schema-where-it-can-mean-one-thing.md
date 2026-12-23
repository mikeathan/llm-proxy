---
id: ADR-0173
title: A tool call is repaired against its schema where it can mean one thing
status: accepted
date: 2026-12-23
subsystems: [agent-loop, mcp, guardrails]
supersedes:
superseded_by:
---

# ADR-0173: A tool call is repaired against its schema where it can mean one thing

## Context
Small models know what to call and get the shape of the call wrong: `"label": ["cpu_percent"]` where a text is wanted (LFM2.5 24B, `conv_20261223134018`, and again in `TestPanelEval` the same day).
Each such call costs a whole turn, and three in a row end the tool. Until now a value sent as text was read (`stacksdk.DecodeArgs`), but only by tools of the stacks and the core; an MCP server got the call as
it was written, and a one-item list stayed refused (ADR-0171's note: "the owner does not want guesses").
The owner, 2026-12-23: fix it "for all capabilities", "as long as we attempt to fix if possible without guessing anything, or report it nicely".

Two open agents, OpenCode and Hermes Agent, repair every tool's call against its schema at one place, only where one reading is possible. Others repair a few shapes, return the parser's error, or hold the
model to the schema while it writes, which cannot be relied on with every local server. Sources: [the design](../PLANS/cross-cutting/solid-assistant-builds.md), *What others do*.

## Decision
- **One gate.** `validateToolArgs` (`backend/internal/core/assistant/tool_exec.go`), which every call of a chat, an automation, a helper and a plan passes, repairs the call with `stacksdk.RepairArgs` against
  the tool's own full schema, whatever the tool is: built in, a stack's, an MCP server's or a source's. The guardrails, the approval card and the tool get the repaired call.
- **Only one reading.** Repaired: a number, a yes or no, a list or an object sent as text (the whole call too); one item where a list is wanted; a list of one where its item is wanted; a number or a yes or no
  where text is wanted; an allowed value in another case; null for an optional value that cannot be null.
- **Never:** a text that may be several items (`a, b`), more than one item for one value, words for a number, `yes` for true, a schema that allows several types, an object with a repeated name, an argument
  the schema does not have.
- **What a guardrail judges is not wrapped, unwrapped or respelled:** an argument whose name has a word for a path, a command, an address or a tool, and all inside it (`guardedWords`).
- **What is left is reported, not guessed.** Every missing or empty required argument is named in one answer; a wrong kind is named by the tool that reads it.
- **The log says which fields were repaired and how** (`tool arguments repaired`), never a value. The model is not told: it costs room in every turn.

## Consequences
- An MCP server gets the types it declared.
- A tool whose schema is wrong about what it takes could now be sent another shape than before. The schema is what the model was shown, so it is the better witness.
- A new argument a guardrail judges needs its word in `guardedWords`; `TestEveryTool_ReadsACallThatWasRepairedAgainstItsSchema` lists the built-in ones left alone.
- A wrong name or a wrong meaning is still the model's fault, and still answered with the names there are.

## Alternatives considered
- **Repair in each tool's decoder.** MCP servers and sources have none of ours, and each new tool would have to remember it.
- **Drop arguments the schema does not have**, as OpenCode does for a closed schema. It hides what the model meant.
- **Split `a, b` into a list.** Often right, sometimes a name with a comma.
- **Refuse a wrong kind at the gate.** A lenient server that works today would stop working.

## Links
- SPEC-001 1.30 · [ADR-0170](ADR-0170-the-tool-failure-limit-falls-on-the-tool-that-fails.md) · [ADR-0171](ADR-0171-a-failed-outside-read-leaves-the-other-reads-running.md) · [ADR-0172](ADR-0172-a-panel-is-drafted-by-naming-its-tool-and-code-builds-its-pieces.md)
