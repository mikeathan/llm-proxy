---
id: ADR-0136
title: A run returns the caller's history followed by what it produced; the sieves shape the request and never the record
status: accepted
date: 2026-12-11
subsystems: [agent-loop]
supersedes:
superseded_by:
---

# ADR-0136: A run returns the caller's history followed by what it produced; the sieves shape the request and never the record

## Context
`Agent.Execute` used to return the run's working history. The physical sieve, the reactive and aggressive sieves and the shrink to a server's reported window replace that working history in place: they cut old messages, drop the middle and add a note, a progress ledger and a warning. The chat service then saved `updated[len(input):]`, which only holds while the working copy only grows.

On vertex (journal 2026-12-01 to 11) this lost data:
- Seven `updatedHistory shorter than llmHistory` warnings, every one after a `critical context pressure - activating physical sieve` line. A compacted copy shorter than the input made the service save **nothing** of the turn: seven stored conversations hold a user message with no reply after it (4 sessions, 7 user-then-user pairs, dates matching the seven warnings).
- Silent cases, with no warning: a compacted copy that was still longer than the input saved the wrong slice (old head or tail messages again, and the sieve's own note, ledger and warning); 6 stored sessions hold tool results already cut by the compress pass (`...[Truncated]...`) although the roadmap said stored results are kept whole.
- `RepairToolPairing` at the start of a run can also shorten the copy, with the same effect on the slice.

## Decision
1. `Execute` returns **the caller's history unchanged, then the run's own messages in order**. The run keeps an append-only `record` (`runSession.record`) next to its working `history`.
2. The record is filled by `flush`, which copies what the run appended since the last flush (`mark`). `reshape` flushes first, then lets a sieve or shrink replace the working history, then moves `mark` to the end, so what the sieve added is sent to the model and never saved. Copies are taken before the sieve can cut a message in place.
3. Callers that slice by the input length (the three chat result handlers) are unchanged and now correct. The automation executor scans the returned history for a fallback answer and gets the whole record instead of a compacted copy.
4. The sieves still compact the working copy between steps (what the model sees, the ledger, the cache prefix are unchanged); only what is returned changed.

## Consequences
- A sieve firing no longer loses the turn or saves a cut result or its own notes. Guards: `TestExecute_ReturnsInputThenTheRunsOwnMessages_AfterTheSieveCompacted` (compress and replace, success path) and `TestExecute_OnError_ReturnsInputThenWhatTheRunProduced`. `TestAgent_PhysicalContextSieve` now asserts the note is in the request and not in the saved history.
- A stored conversation made before this change may hold a sieve note, ledger or warning and cut results; they are still recognised (`IsAgentControlMessage`) and are not rewritten.
- Any new code that replaces `runSession.history` must go through `reshape`; a bare assignment would drop the run's unflushed messages from the record.
- The `updatedHistory shorter` warnings in the chat service stay as a guard; they should no longer appear.

## Alternatives considered
- **Run the sieves on a copy used only for the request.** The working history would stay append-only, but what the model sees would change from step to step (the ledger, the note replacing itself, the cache prefix); too large a change for a data-loss fix.
- **Tag every append site with a helper** (`s.add`). Some appends go through a pointer (`processToolCalls(&s.history)`, `executeTurn`), so a helper would have had to change those signatures too, and a missed site would lose a message silently. Copying the unaccounted tail at the points the history is replaced covers them all.
- **Fix it in the chat service** (match messages by content). The service cannot tell a sieve's copy from the model's own message.
