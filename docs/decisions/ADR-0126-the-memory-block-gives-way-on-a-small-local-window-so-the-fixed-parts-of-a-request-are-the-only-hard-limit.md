---
id: ADR-0126
title: The memory block gives way on a small local window, so the fixed parts of a request are the only hard limit
status: accepted
date: 2026-12-09
subsystems: [agent-loop, memory]
supersedes:
superseded_by:
---

# ADR-0126: The memory block gives way on a small local window, so the fixed parts of a request are the only hard limit

## Context
The first request of a General chat on an 8192-token local window sat 2 characters under its limit (16,384 of 16,386 at the default 3.0 characters a token; `TestFirstChatRequest_FitsAnEightKWindow`), and had been within about 10 characters before (learnings, agent-loop, 2026-12-08). Every new word in the profile, every tool and every change to the prompt had to be paid for somewhere else. Tool schemas are 53% of the request; the memory block is the one part sized from a share (8%) of the window, not from what is left of it. Trimming prompt wording again does not scale, raising the limit or the characters-per-token ratio risks the overflow vertex hit on 2026-11-21 (8724 tokens), and tool descriptions are tuned behaviour (pitfall 57; small-window plan).

## Decision
We will size the memory block (and recall, which shares its cap) once per run as `elasticMemoryChars(cap, limit, fixed)`: the share's cap, cut so the head system message, the tool schemas and the save guidance, measured with no memory, plus 4% of the request limit for the conversation fit the limit, never below the 400-character floor. It applies to local workloads only (a cloud allowance is not a window). The fixed parts are measured from the head system message and the tools, never from the conversation. The size test becomes a ledger: it fails only when the fixed parts with the floor and the conversation room do not fit, and logs each part and the margin.

## Consequences
- A window that fits keeps today's cap; on an 8k window before the model's ratio is learned, memory is about 1,070 characters (of 1,747) and the first question has about 650 characters of room that it did not have. At the observed ratio (3.9) nothing changes.
- A longer prompt or a new tool on a small window squeezes memory instead of overflowing; the test fails only when the fixed parts alone are too big.
- The size is fixed per run, so the block stays byte-identical across turns. A newly learned ratio can change it between runs: at most one cache miss.
- The operator preview shows the share's cap and says "up to"; it has no run's tools to measure. The save reminder that rides on the user message counts as a fixed part.
- The memory cap is now a contract of SPEC memory.md (§Budget, changelog).

## Alternatives considered
- **Raise the window budget or the characters-per-token ratio** — the one change that can break an 8k chat.
- **Trim profile wording again** — paid once (ADR-0125) and does not scale.
- **Shorten tool descriptions or drop the save guidance** — tuned behaviour; the small-window plan skipped it on purpose.
- **A test that only prints the margin** — no protection by itself.

## Links
- ADR-0125; the prompt-placeholders and small-window-tools handoffs (harvested 2026-12-09 into `docs/PLANS/README.md` → Follow-ups left by archived plans); SPEC memory.md.
