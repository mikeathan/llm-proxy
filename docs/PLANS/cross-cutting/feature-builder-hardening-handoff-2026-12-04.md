---
status: partial
date: 2026-12-05
last_reviewed: 2026-12-05
related_specs: [SPEC-008, SPEC-003]
constitution_references: [I.1, I.2, I.3]
related_plans: [sources-and-panels.md, feature-builder-tier-a-handoff-2026-12-02.md]
evidence: Owner, 2026-12-05: build all seven proposed features and automate the three Tier A live checks. Tests in stacks/agents/sources (idle, query_key, post, moved, transient), mcpclient/pin_test.go, stacks/agents/live_checks_test.go, frontend sources.test.ts and component tests.
---

# Feature Builder next features (handoff, v0.171.0)

(Replaces the v0.170.0 hardening handoff; its work, PR #373, is merged. The filename keeps its old date so links stay valid.)

**Branch:** `feature-builder-next-features`, from `origin/main` at v0.170.0. **Nothing is committed or pushed.** ADR-0113, 0114, 0115 are `proposed`; SPEC-008 is 2.17 and amends "a read is a GET" (II.10).

## Built
1. Shared keyed client per trust (pin), idle sweep 2 min, closed on stop (ADR-0113).
2. Key in the address, `auth_kind: query` (ADR-0114).
3. Last good reading on cards with its age; refusals still red (ADR-0113).
4. POST reads with a fixed body, never retried (ADR-0115).
5. MCP servers on the certificate pin, with Trust this certificate, and Basic on the MCP form (ADR-0113).
6. Usual panel: **Jellyfin films and Portainer containers** (a count over Docker's ContainerList, sourced from docs.portainer.io/api/examples; not run against a real Portainer). Pi-hole is not shipped (owner has none).
7. "A read may have moved" + Find reads again after a 404 on a read that worked.
Live checks 17, 10 and 14 are automated against stand-in servers/mocks (Go and Vitest), plus a click guard in `PanelActions` found by check 14.

## Checks run
`GOWORK=off go test -race ./...` in `stacks/agents`; `go build ./... && go test ./...` and `go run ./tools/check-complexity/` in `backend`; frontend `npm test` (4060 pass) and `npm run build`. **Not run:** anything on vertex; a real Jellyfin, GitHub, Plex, Basic or https-MCP service; `npm run test:visual` (about 21 specs already fail on main).

## Left for the owner (in order)
1. Review and commit the branch (bigger PR is fine), merge, deploy.
2. On vertex: test a query-key source (Plex), a POST read, an https MCP server with the pin and a Basic-auth one; confirm a restarted service keeps its last reading on the card.
3. On vertex: add a Portainer source with a read `/api/endpoints/<id>/docker/containers/json?all=true` and the value `[*].Id`, and confirm the usual panel is offered and counts containers.

## First file
`stacks/agents/sources/clients.go`.
