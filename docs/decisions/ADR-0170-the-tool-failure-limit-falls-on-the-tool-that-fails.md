---
id: ADR-0170
title: In a chat the tool-failure limit falls on the tool that fails, not on every tool
status: accepted
date: 2026-12-23
subsystems: [agent-loop, mcp]
supersedes:
superseded_by:
---

# ADR-0170: In a chat the tool-failure limit falls on the tool that fails, not on every tool

## Context
Three failures in a row, of whichever tools, ended every tool for the rest of a chat run (SPEC-001 §II.6). In `conv_20261223134018` a drafting tool was refused three times, and the model's next call,
the `weather` read that would have shown it the right paths, was then refused too. The journal from 2026-11-20 to 2026-12-23 has 11 calls refused this way, five of them of another tool than the one that
failed last. ADR-0158 had already taken refusals that carry the answer out of that count, for the same reason. The owner approved the change on 2026-12-23.

## Decision
- In a chat, a tool that fails `toolFailureStreakLimit` (3) times with no successful call of any tool between is **stopped**: its calls are answered with `prompts.ToolStoppedPrompt` and do not run. Every other
  tool stays usable. A success of any tool opens the stopped one again, because it may have shown what the failing call lacked.
- All of a chat's tools together end at `runFailureStreakLimit` (6) consecutive failures. Calls of a stopped tool count towards it.
- An automation is unchanged: three in a row, of whichever tools, fail the run.

## Consequences
- A failing draft no longer costs the read that would correct it.
- A chat may make up to three more failing calls than before, each bounded by its own time limit, before it must answer.
- A failure that says what is wrong matters more than the limit: every tool names the wrong argument (`stacksdk.DecodeArgs`), and a test holds each schema to it.

## Alternatives considered
- **Raise the one limit.** It spends more calls on the failing tool and still ends the others.
- **Stop the failing tool for the rest of the run.** It would refuse the corrected draft after the read that corrected it.
- **The same rule for automations.** Nobody is there to notice a run that worked around a broken tool; the owner did not ask for it.

## Links
- `docs/SPECS/agent-loop.md` §II.6 · `docs/learnings/agent-loop.md`, `docs/learnings/mcp.md` (2026-12-23) · ADR-0158
