---
id: ADR-0158
title: A refusal that carries the answer is guidance and is not counted as a tool failure
status: proposed
date: 2026-12-21
subsystems: [agent-loop, mcp]
supersedes:
superseded_by:
---

# ADR-0158: A refusal that carries the answer is guidance and is not counted as a tool failure

## Context
`toolFailureStreakLimit` (3) suppresses every tool for the rest of a chat run after three consecutive errored calls (`docs/SPECS/agent-loop.md`,
"Consecutive tool-failure bound"). In `conv_20261221164624` the third failure was a script draft refused with the tool's own answer
(`{status:"ambiguous",candidates:[…]}` through a dry run), after which the model could not use the names it had just been shown. The same answer probed
directly counts as a success and resets the streak, so the count depended on which tool delivered the answer, not on what the model learned.

## Decision
A refusal that carries the answer the call was checked against (a draft whose fields the real answer does not hold: script calls, `propose_mcp_read`,
`propose_panel`) is marked `stacksdk.ToolResult.Corrective`, reaches the loop as `models.ErrCorrectiveRefusal`, and:
- neither adds to the consecutive-failure streak nor resets it;
- counts against its own tool (`revisionsPerTool`, 3); the third ends that tool for the run, with its own wording (`prompts.ToolRevisionsSpentPrompt`),
  and no other tool.
A panel draft is marked only when every failed piece carries an answer. A server's own refusal, a missing argument and every other error stay plain failures. The nag for a call repeated unchanged restates the earlier result (or, when the sieve cut it, says only that the call is identical), on every channel, instead of saying it succeeded.

## Alternatives considered
- **Count only identical repeated failures.** Identical repeats are already stopped by the repetition detector; this would remove the only stop on varied
  flailing (the UUID, then the integration name, then invented names, before any refusal had content).
- **Exempt `propose_*` tools by name.** Tool-specific, and unbounded: twenty different wrong drafts would run.
- **Leave it.** A run that was shown the right names is still cut off.

## Consequences
- A draft may be revised three times per tool per run, each refusal carrying the answer; the model's other tools keep their own count.
- The `stacks/sdk` result gains a field; a stack that does not set it behaves as before.
- Not solved by this: a 16,384-token serving window (journal 16:46:57, "stale metadata corrected") makes the context sieve fire at about 22.8k characters,
  which ends a small-window run whatever the failure bound says. That is the tool-room plan (ADR-0155, ADR-0157).

## Links
- `docs/learnings/mcp.md` (2026-12-21, `conv_20261221164624`); `docs/PLANS/cross-cutting/mcp-script-builds-and-tool-room-handoff-2026-12-21.md`.
