---
status: partial
date: 2026-11-29
last_reviewed: 2026-11-29
related_specs: [SPEC-007, SPEC-003, SPEC-006, SPEC-009, SPEC-001]
constitution_references: [II.3, III.3, V.2]
related_plans: [feature-builder-tier-a-design.md, feature-builder-examples.md, feature-builder-plugins.md]
evidence: Written 2026-11-29 after A1 (read only). No code, build or test was run except ./scripts/check-agent-harness.sh.
---

# Feature Builder, Tier A: handoff (after A1)

**Status:** partial. The design is approved (G1 to G5). A1 (read and ground) is done and recorded in the design's "A1 findings". No code exists.

## Branch and commit state

- #331 (docs, A1) is merged. A2 is on branch `feature-builder-a2-catalog` (worktree `/Users/mikeathan/dev/llm-proxy-feature-builder`), from `origin/main` at `ecdae97a`; see its PR. VERSION 0.146.0 (the uncommitted Mastodon work in `/Users/mikeathan/dev/llm-proxy` also claims 0.146.0: bump one of them when both are ready).
- **Not on this branch:** the uncommitted Mastodon account source on `newsroom-x-search-source`. It needs its own branch and review.

## What is built

A1 findings (design). **A2:** `backend/internal/core/capabilities` (pure: `Build`, `Check`, `Render`, tests), `LocalToolRegistry.Offers`, `Module.Fix` and a fix text on the scoped tools (reminders, journal, session search, radio digest), tool `capabilities` (`models.ToolCapabilities`, category `system`, read-only, manifest in `system.json`). Checks run: `cd backend && go build ./... && go test ./...` (pass), `go run ./tools/check-complexity/` (no new violations), `./scripts/check-agent-harness.sh`. **Not run:** the live service on vertex, `-race`, any frontend check (no frontend change).

## What is left, in order

1. **G5 is OPEN, deferred by the owner to A4 (2026-11-29); do not treat it as settled and do not ask before A4.**
2. **A1 leftovers (read only):** per host check, can it run on demand and what root it needs (`core/netaudit/hostprivilege.go`, `hostwatch.go`, `flaws.go`, `agentwatch/scan.go`, helper catalogue `platform/privhelper/catalog/host.go`); how the passphrase is asked mid-chat; a harmless probe of `python3 -c` and `find` reaching outside a grant on macOS and Linux (needs the owner's okay).
3. **A2 leftovers:** show tools hidden by a gate, run network scope or profile as unavailable with the fix (see the learnings line in `docs/learnings/tool-registry.md`); stack tools. **A3** scan profiles = new rows in the mode table (`core/netaudit/mode.go`, `nmap/argv.go`) plus a vetted script list; no scripts first. **A4** granted folders: write the III.3 ADR first, owner accepts it before code; unify `FileSystem.AllowedPaths` and the terminal's `AllowedExternalPaths` (`models/config.go:324`). **A5** host checks as tools. **A6** draft and request log. **A7** assistant cards (extend `GuardrailBanner.vue`), capability panel, Automations page: mocks and sign-off first. **A8** docs.

## What each item needs from the owner

G5 answer (now); okay to run the probe; ADR acceptance (A4); vetted-script list (A3 follow-up); mock sign-off (A7); `npm run test:visual` compared with the 20 specs that already failed on a pristine tree on 2026-11-28.

## Traps found

- `stacks/newsroom` is not in `go.work`: use `cd stacks/newsroom && GOWORK=off go test ./...`.
- `FileSystem.AllowedPaths` and the terminal's `AllowedExternalPaths` are two lists.
- III.3 says "strictly jailed"; the code allows configured extra folders: the ADR reconciles, not bypasses.
- The harness check fails if an open plan is not linked from a `docs/subsystems/` hub.
- The model never supplies an nmap flag; keep it so (`nmap/argv.go` header).
- Tool ids in the examples are confirmed only for `network_scan`, `network_findings`, `radio_digest`, `get_network_info`, `fetch_url`, `execute_terminal_command`, file tools, reminders, Newsroom follow/list.

## First file to open

`docs/PLANS/cross-cutting/feature-builder-tier-a-design.md` (A1 findings), then load `task-planning`, read `.agents/rules/go-staff-engineer.md`, start A2 test first.
