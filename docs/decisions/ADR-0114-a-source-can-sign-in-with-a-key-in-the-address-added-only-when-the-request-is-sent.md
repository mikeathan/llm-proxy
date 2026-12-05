---
id: ADR-0114
title: A source can sign in with a key in the address, added only when the request is sent
status: proposed
date: 2026-12-05
subsystems: [mcp, admin-ui]
supersedes:
superseded_by:
---

# ADR-0114: A source can sign in with a key in the address, added only when the request is sent

## Context
Some LAN services (Plex, older Pi-hole, Sonarr with `apikey`) take their key only as a query parameter. A secret in a URL is the riskiest place for one: addresses are logged, shown and copied.

## Decision
`auth_kind: query` signs in with a sealed key added as one query parameter (`auth_header` holds the parameter name, a letter then up to 39 letters, digits, `-`, `_`, `.`). The key is added at send time only: never saved in a read's path or the source address, never in a draft, a tool result or an error (every read failure is a fixed phrase). A read that already names that parameter is refused. MCP servers refuse the kind, because their addresses appear in more places.

## Consequences
- The key still travels in the request line, so it can appear in the service's own logs and any proxy's; the form says to use this only for a service that takes its key nowhere else.
- Check: `sources/query_key_test.go` proves the key is absent from every error and saved shape.
