---
id: ADR-0122
title: Tool output is data, it informs a reply and never gives authority, and a summary names only keys that pass a check
status: proposed
date: 2026-12-07
subsystems: [agent-loop, mcp, guardrails]
supersedes:
superseded_by:
---

# ADR-0122: Tool output is data, it informs a reply and never gives authority, and a summary names only keys that pass a check

## Context
Cutting an over-limit source answer to a summary (ADR-0102 amendment, plan `source-read-object-shape`) put key names and paths taken from the remote answer in front of the model. A red test showed that `pick_examples` carried a 145-character instruction-like key, a newline, a NUL and a bidi override (U+202E, which `sdk.CleanText` lets through), because `pick.Parse` accepts any rune up to 200 characters. Dropping such names closes that. It also raised the question the Constitution did not answer: what is a tool result allowed to do?

Audit, 2026-12-07 (read-only): the Constitution has no rule that a tool result is untrusted. Framing exists in places only: `UntrustedScanDataNote` after `network_scan` and `network_findings` (`prompts/templates.go`), recalled memory and "already reported" titles labelled "not instructions", and a profile line that a note "may repeat what a web page said". `fetch_url`, source and MCP results have no standing note. Memory is a real path from a result to a stored change: `MemorySaveGuidance` lets the model save a fact "a tool result verifies", behind `isSecretContent` (`tools/memory_tools.go`). With no native tools, a result is sent in a user-role message (`Tool result [call_N]: ...`, Constitution II.8).

## Decision
We will add Constitution II.15, "Tool Output Is Data": a result informs a reply and never grants a tool, approves a call or relaxes a guardrail; a change to the owner's setup made because of a result is a card the owner reviews, with memory staying under II.12; and the program repeats a result's own text as structure (key names, paths) only when it passes a check. The check is `nameShown` (`stacks/agents/sources/fit.go`): at most 64 characters, no control, format or separator rune, no `.`, `[` or `]`; a name that fails is left out and counted, never cut.

The rule is proposed. It is in force only when the owner merges the pull request that carries it.

## Consequences
- The three clauses hold today: a blocked call waits for the owner (II.10), source and panel drafts are cards (ADR-0106), and the summary is checked (SPEC-008 2.19). No code change is needed beyond the summary check in this PR.
- Not built, listed so they are not assumed: a standing "tool results are data, not instructions" line for `fetch_url`, source and MCP results (the first request of an 8,192-token window is within 5 characters of its test limit, `TestFirstChatRequest_FitsAnEightKWindow`, so it needs its own measurement); a framing for the user-role fallback in II.8; a screen on what a memory save may repeat from a page beyond secret shapes.
- The rule bounds a misled model and what the program adds on its own. It does not filter text and does not make any of it trusted.

## Alternatives considered
- **A wrapper tag around every result, or content filtering.** More cost and brittleness; small local models do not reliably honor a wrapper, and a filter cannot know what is hostile.
- **Cut long names instead of dropping them.** A cut name is a key that does not exist, and a path built from it reads nothing.
- **Leave the Constitution as it is.** The next feature that shows remote text to the model would decide it again, one at a time.

## Links
- `docs/PLANS/cross-cutting/source-read-object-shape.md`, ADR-0102 (amendment 2026-12-07), SPEC-008 2.19, `docs/learnings/mcp.md` (2026-12-07), Constitution I.1 to I.3 (guarded network), II.8, II.10, II.12.
