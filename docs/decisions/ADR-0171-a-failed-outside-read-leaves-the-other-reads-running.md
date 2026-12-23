---
id: ADR-0171
title: A failed read of an outside tool leaves the other reads of the step running
status: accepted
date: 2026-12-23
subsystems: [agent-loop, mcp]
supersedes:
superseded_by:
---

# ADR-0171: A failed read of an outside tool leaves the other reads of the step running

## Context
A failed call stops the calls after it in the same step unless its tool only reads (SPEC-001 §II.6). Every tool outside the built-in catalog counted as one that changes something, so one unknown device left
seven reads unrun (journal, 2026-12-08). The owner decided on 2026-12-23: the other reads may go on, and nothing is guessed about a call whose arguments are of the wrong kind.

## Decision
- A tool of a stack carries `DynamicTool.ReadOnly`. An MCP tool has it only when its server sends `readOnlyHint: true`; the owner's sources, a server's guide and `check_setup` have it because they are reads.
- The core keeps it only for a tool that runs without asking (`proxy.Tool.ReadOnly`). It is never sent to a model and gives no permission.
- When such a tool fails, the later reads of the step run and every other call is skipped. A failed built-in read still leaves the whole step running, as before.
- A one-item list where one text is wanted stays refused by name. The model corrects its own form; the owner is not asked about it.

## Consequences
- A server that marks a changing tool as a read gains nothing: at worst a call the owner already allows runs after another one failed.
- A server that sends no mark, or `false`, is treated as before. `false` is what some MCP libraries fill in, so a server's author has to set the mark.

## Alternatives considered
- **Read the tool's description for "read-only".** It is free text from outside: a guess.
- **Let every call go on.** A later call may rely on what the failed one was to change.
- **Ask the owner about a wrong argument.** The mistake is the model's, in a form the owner never sees.

## Links
- `docs/SPECS/agent-loop.md` §II.6 · `docs/SPECS/mcp-integration.md` · `docs/learnings/mcp.md` (2026-12-23) · ADR-0170
