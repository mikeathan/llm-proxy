---
id: ADR-0183
title: A stack may ask whether a page changed, through the Fetch port
status: proposed
date: 2026-12-24
subsystems: [autonomy]
supersedes:
superseded_by:
---

# ADR-0183: A stack may ask whether a page changed, through the Fetch port

## Context
The Newsroom read every feed in full on every collection, one after another. On 2026-12-24, 39 of the 64 catalog and candidate addresses that answered sent an
`ETag` or a `Last-Modified`. To read more often, and just before a brief is written, the same bytes should not travel each time. The Fetch port gives a stack no
request headers on purpose: a stack must not be able to send a cookie, a key or a made-up identity.

## Decision
We will add two fields to the request, `IfNoneMatch` and `IfModifiedSince`, and three to the answer, `NotModified`, `ETag` and `LastModified`. The core checks
the marks (length, printable characters) and writes the two headers itself. No other header becomes reachable. The stack keeps the marks and the last good items
in memory only, so a restart reads every feed once in full.

## Consequences
- Reading a section again just before writing is cheap, so a brief is made from headlines at most 20 minutes old.
- A server that gives a unique mark could recognise the installation between reads. Marks are per address and never sent elsewhere.
- Every implementation of the port must treat an unset mark as "send it all".

## Alternatives considered
- **A general header map on the port**: opens cookies and keys to a stack for the sake of two headers.
- **A cache inside the core's fetch**: hides from the stack whether something changed, and keeps pages the core has no use for.
- **Reading less often**: the brief was already behind (sections collected 79 minutes before writing, median).

## Links
- SPEC-013 1.47; `stacks/sdk/ports.go`, `backend/internal/core/stackport/fetch.go`, `stacks/newsroom/sources/feed.go`
- Plan: `docs/PLANS/ARCHIVE/autonomy/newsroom-review-2026-12-24.md`
