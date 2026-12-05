---
id: ADR-0115
title: A source read can be a POST with a fixed body and is never tried again
status: proposed
date: 2026-12-05
subsystems: [mcp, admin-ui]
supersedes:
superseded_by:
---

# ADR-0115: A source read can be a POST with a fixed body and is never tried again

## Context
SPEC-008 II.10 said a read is a GET. GraphQL and search services (Sonarr/Radarr lookups, Home Assistant templates) answer a question only to a POST body. A POST is not idempotent, so the one retry of ADR-0112 must not apply.

## Decision
A read has `method` (GET or POST; GET is stored as empty) and `body` (JSON object or list, at most 4096 bytes, no key named like a secret). The assistant picks the read; it cannot change the body, so a POST read is still a saved question the owner approved. A POST is sent once: no 400 ms retry. A chained read (`from`) stays a GET. The call stays read-only in the contract sense: a source is for reading, and the form says so.

## Consequences
- SPEC-008 II.10 is amended ("a read is a GET" becomes "a GET, or a POST with a fixed body").
- An owner can still save a POST that changes something; the body hint says never to. Nothing blocks it beyond the secret-key check.
- Check: `sources/post_test.go` (never retried, body limits, secret keys, chained read refused).
