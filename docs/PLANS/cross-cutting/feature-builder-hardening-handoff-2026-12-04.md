---
status: partial
date: 2026-12-04
last_reviewed: 2026-12-04
related_specs: [SPEC-008, SPEC-003]
constitution_references: [I.1, I.2, I.3]
related_plans: [sources-and-panels.md, feature-builder-tier-a-handoff-2026-12-02.md]
evidence: Owner, 2026-12-04, after #372 merged and deployed: sweep the Feature Builder for bugs, performance and missing features, fix, and list more. Tests in stacks/agents/sources/idle_test.go, retry_test.go and mcpclient/basic_test.go.
---

# Feature Builder hardening and next features (handoff, v0.170.0)

**Branch:** `feature-builder-hardening`, from `origin/main` at v0.169.0 (#372). PR #373; merge order: none. ADR-0112 is `proposed`.

## Built
- **Leak fixed:** a source read left its per-read client's keep-alive connection open (a socket and two goroutines for 90 s per read). It now closes it.
- **Self-healing read:** one retry after 400 ms for a dropped or refused connection or 502/503/504; every other answer is final.
- **Basic sign-in** for sources (`auth_kind: basic`, typed as `user:password`, sealed whole), offered in the source form (label "Password"), drafts and the propose schema; a value without a user and a colon is refused at save, at test and in the form.
- **Swept and found sound** (no change): the ledger (20 entries, 32 KB each), value watches (20), panels (24, 8 pieces), the reader's cache and locks (`Forget`), chained reads (depth 1), body cap (1 MB), the 15 s and 45 s limits, frontend polling.
- Checks are listed in the PR. **Not run:** anything on vertex; Basic against a real service; the 21 visual specs that fail on main.

## Proposed next (not built; each needs the owner's yes, in this order)
1. **A shared, keyed HTTP client per source** (saves the TLS handshake per read). Measure first: time a panel of six reads on an https source.
2. **Key in the query string** (`?api_key=`, Plex, older Pi-hole) as a fourth sign-in kind. It puts a secret in a URL, so its words and the log redaction need an ADR first.
3. **Source health on the card**: a panel piece whose read failed twice shows "last good reading, 12 min ago" instead of a red card (the reader already keeps the last reading).
4. **POST reads** with a fixed body (GraphQL, Sonarr/Radarr queries): a change to the "a read is a GET" contract in SPEC-008 II.10.
5. **MCP servers on the certificate pin** (ADR-0111 consequence), and Basic on the MCP form.
6. **Panel templates**: "Add the usual panel for this source" for Jellyfin, Pi-hole and Portainer, from a fixed list in the repo.
7. **Self-healing**: when a source read fails with a 404 after it worked, offer "Find reads again" with its API description.

## Left for the owner
- After deploy: add a source on a Basic-auth service and test a read; confirm a stopped-and-restarted service no longer shows a red card for one refresh.

## First file
`stacks/agents/sources/sources.go` (`sendOrRetry`, `send`).
