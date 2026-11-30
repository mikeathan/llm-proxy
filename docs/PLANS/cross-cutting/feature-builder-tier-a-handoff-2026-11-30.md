---
status: partial
date: 2026-11-30
last_reviewed: 2026-11-30
related_specs: [SPEC-007, SPEC-003, SPEC-006, SPEC-009, SPEC-001]
constitution_references: [II.3, III.3, V.2]
related_plans: [feature-builder-tier-a-design.md, feature-builder-examples.md, feature-builder-plugins.md]
evidence: Written 2026-11-30 after A3 (profile table, off-switch, catalog). Checks run are listed below.
---

# Feature Builder, Tier A: handoff (after A3)

**Status:** partial. The design is approved (G1 to G5). A1, A2 and the first slice of A3 are built.

## Branch and commit state

- #331 (docs, A1), #332 (A2, v0.146.0) and #333 (Mastodon account, v0.147.0) are merged. Branch `newsroom-multi-tag-input` (pushed with its PR) holds three things: several Mastodon tags in one source (v0.148.0), the visible too-many-sources message, and A3. Merge it before starting A4 so A4 branches off `main`.

## What is built

**A2** as before (`core/capabilities`, `LocalToolRegistry.Offers`, `Module.Fix`, tool `capabilities`).
**A3, slice 1 (no new scan, no script):** `netaudit.Profiles` (`core/netaudit/mode.go`) = the four ordinary modes (discover, ports, services, checks) as named profiles with a label, a purpose and what each sends (checks: the count of reviewed scripts, from `CheckScriptNames`). `models.NetauditConfig.ProfilesOff` (`profiles_off` in the netaudit settings file; empty = all on). `Scope.ProfileOn` reads it per call; `Service.WithProfileGate` refuses a profile that is off with `ErrProfileOff` before the authorizer or the engine (chat, scheduled audit and recheck all pass through `Scan`); `scantool.explain` turns it into `ErrToolUnavailable` so the loop stops retrying. The `capabilities` tool lists the profiles after the tools (`capabilities.RenderProfiles`, wired by `app/scanprofiles.go`), the off ones with the fix. Escape tests added: a flag, a script name, two modes or a capitalised name in the mode field is refused (`scan_test.go`); the existing ones (`argv_test.go`: no flag from a request, no script name from a request, ports never a flag) still pass. **`mode` stays the tool argument**; renaming it to "profile" would change the public tool and needs the owner.
Checks run: `cd backend && go build ./... && go test ./...` (pass), `go run ./tools/check-complexity/` (no new violation), `cd frontend && npm test` and `npm run build` (pass, for the tag change), `./scripts/check-agent-harness.sh`. **Not run:** the live service on vertex, `-race`, `npm run test:visual`.

## What is left, in order

1. **G5 is OPEN, deferred by the owner to A4 (2026-11-29); do not ask before A4.**
2. **A3 slice 2, needs the owner:** (a) a settings control to switch a profile on or off. Turning one **on** is a widening (G2) and needs the passphrase step-up the decoys and router-log switches use (`DecoysEnabled` in `models/netaudit_config.go` and its handler); turning one off needs none. Until then `profiles_off` is set by editing the file. (b) The **vetted-script list**: Shares, Web server look and TLS look all need scripts, and G3 says the owner reviews the list before any script beyond `CheckScriptNames` is allowed. No profile was added for them. (c) Whether to rename the tool argument `mode` to `profile`.
3. **A1 leftovers (read only):** per host check, can it run on demand and what root it needs (`core/netaudit/hostprivilege.go`, `hostwatch.go`, `flaws.go`, `agentwatch/scan.go`, `platform/privhelper/catalog/host.go`); how the passphrase is asked mid-chat; a harmless probe of `python3 -c` and `find` reaching outside a grant (needs the owner's okay).
4. **A2 leftovers:** tools hidden by a gate or network scope; stack tools. **A4** granted folders (ADR first; owner accepts it before code; unify `FileSystem.AllowedPaths` and `AllowedExternalPaths`, `models/config.go:324`). **A5** host checks as tools. **A6** draft and request log. **A7** assistant cards, capability panel, Automations page: mocks and sign-off first. **A8** docs.

## Traps found

- `stacks/newsroom` is not in `go.work`: use `cd stacks/newsroom && GOWORK=off go test ./...`.
- `FileSystem.AllowedPaths` and the terminal's `AllowedExternalPaths` are two lists.
- III.3 says "strictly jailed"; the code allows configured extra folders: the ADR reconciles, not bypasses.
- The harness check fails if an open plan is not linked from a `docs/subsystems/` hub.
- The model never supplies an nmap flag; keep it so (`nmap/argv.go` header). A profile is a mode-table row; nothing at run time adds one.
- A fresh worktree has no `node_modules`: `npm ci` in `frontend/` first. The built `frontend_dist/index.html` is tracked and must be committed with frontend changes.
- Tool ids in the examples are confirmed only for `network_scan`, `network_findings`, `radio_digest`, `get_network_info`, `fetch_url`, `execute_terminal_command`, file tools, reminders, Newsroom follow/list.

## First file to open

`docs/PLANS/cross-cutting/feature-builder-tier-a-design.md` (A1 findings and the A3 row), then `core/netaudit/mode.go`; load `task-planning` and read `.agents/rules/go-staff-engineer.md`.
