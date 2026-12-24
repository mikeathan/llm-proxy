---
id: ADR-0184
title: A watch judges an item once, delivers it from the feed, and may end by itself
status: proposed
date: 2026-12-24
subsystems: [autonomy]
supersedes:
superseded_by:
---

# ADR-0184: A watch judges an item once, delivers it from the feed, and may end by itself

## Context
A watch recorded its items as seen only after its message went out. With a channel that was missing or refused, every check judged the same items again,
brought back entries the owner had cleared and undid "Not for me". A story also ends, but a watch on it did not: it went on calling the model until deleted.
"Check now" held the request open while the model worked, so a slow model looked like a broken page.

## Decision
We will record items as seen once the findings are in the feed, and let an entry wait there (`waiting`) until its message goes out; the next check sends it
without asking a model again. A watch may carry `quiet_end`: with nothing new for that long it switches itself off, says so, and keeps what it found. A follow
begun from a story sets it to 7 days; the owner can turn that off. "Check now" starts the check and answers at once; its state is read on the watch.

## Consequences
- Items are judged once whatever the channel does; a message can arrive a check late, never twice for the same entry.
- A watch can be off without the owner having done it, so the page must say when and why, with one press to follow again.
- A client must read the watch to learn how a check ended; the old answer with the outcome is gone.

## Alternatives considered
- **Dropping a message that cannot be sent**: loses it silently.
- **A separate outbox**: a second store for what the feed already holds.
- **Deleting the watch at its end**: loses what it learned and hides that it ended.

## Links
- SPEC-013 1.47; `stacks/newsroom/watches/runner.go`, `stacks/newsroom/watchchecks.go`
- Plan: `docs/PLANS/ARCHIVE/autonomy/newsroom-review-2026-12-24.md`
