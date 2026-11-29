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

- Branch `feature-builder-tier-a`, from `origin/main` at `ff96fe9e`, in the worktree `/Users/mikeathan/dev/llm-proxy-feature-builder` (made so the Mastodon work stayed untouched). Docs only. Pull request: see the PR for this branch; merge order: any.
- **Not on this branch:** the uncommitted Mastodon account source (v0.146.0) in `/Users/mikeathan/dev/llm-proxy` on `newsroom-x-search-source` (already merged as #330). It needs its own branch off `main` and its own review; its files were not touched. I removed the Mastodon claim from `sources-and-more-connectors.md` here, so that plan says the account is not built until that PR lands (then restore the row).

## What is built

Plans only: the parent plan, the design with A1 findings, 34 examples. Checks run: `./scripts/check-agent-harness.sh` (see the PR). **Not run:** any build or test (no code changed).

## What is left, in order

1. **Owner checkpoint (G5):** removing `python3` from the default allow-list breaks `data/templates/sandbox-conformance-probe.md:124` and any "run a script" task; removing `bash`/`sh` breaks `smoke-test.md:47`. Confirm, or keep them when no folder is granted.
2. **A1 leftovers (read only):** per host check, can it run on demand and what root it needs (`core/netaudit/hostprivilege.go`, `hostwatch.go`, `flaws.go`, `agentwatch/scan.go`, helper catalogue `platform/privhelper/catalog/host.go`); how the passphrase is asked mid-chat; a harmless probe of `python3 -c` and `find` reaching outside a grant on macOS and Linux (needs the owner's okay).
3. **A2** catalog and `capabilities` tool, test first. **A3** scan profiles = new rows in the mode table (`core/netaudit/mode.go`, `nmap/argv.go`) plus a vetted script list; no scripts first. **A4** granted folders: write the III.3 ADR first, owner accepts it before code; unify `FileSystem.AllowedPaths` and the terminal's `AllowedExternalPaths` (`models/config.go:324`). **A5** host checks as tools. **A6** draft and request log. **A7** assistant cards (extend `GuardrailBanner.vue`), capability panel, Automations page: mocks and sign-off first. **A8** docs.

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
