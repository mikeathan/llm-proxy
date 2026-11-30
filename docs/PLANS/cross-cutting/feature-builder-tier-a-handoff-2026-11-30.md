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

- Merged: #331 (docs, A1), #332 (A2), #333 (Mastodon account), #334 (several tags and A3 slice 1, v0.148.0).
- Branch `feature-builder-a5-host-look` (off `main` at e1aac8e6, **uncommitted, not pushed**, owner has not approved a commit): A5 slice 1, v0.149.0, plus the A1 (c) and (d) findings and a repair of a damaged learnings line. A stash named `stale-newsroom-x-search-source-2026-11-30` holds old copies of work already on `main`; drop it when you agree.

## What is built

**A2** as before (`core/capabilities`, `LocalToolRegistry.Offers`, `Module.Fix`, tool `capabilities`).
**A3, slice 1 (no new scan, no script):** `netaudit.Profiles` (`core/netaudit/mode.go`) = the four ordinary modes (discover, ports, services, checks) as named profiles with a label, a purpose and what each sends (checks: the count of reviewed scripts, from `CheckScriptNames`). `models.NetauditConfig.ProfilesOff` (`profiles_off` in the netaudit settings file; empty = all on). `Scope.ProfileOn` reads it per call; `Service.WithProfileGate` refuses a profile that is off with `ErrProfileOff` before the authorizer or the engine (chat, scheduled audit and recheck all pass through `Scan`); `scantool.explain` turns it into `ErrToolUnavailable` so the loop stops retrying. The `capabilities` tool lists the profiles after the tools (`capabilities.RenderProfiles`, wired by `app/scanprofiles.go`), the off ones with the fix. Escape tests added: a flag, a script name, two modes or a capitalised name in the mode field is refused (`scan_test.go`); the existing ones (`argv_test.go`: no flag from a request, no script name from a request, ports never a flag) still pass. **`mode` stays the tool argument**; renaming it to "profile" would change the public tool and needs the owner.
Checks run: `cd backend && go build ./... && go test ./...` (pass), `go run ./tools/check-complexity/` (no new violation), `cd frontend && npm test` and `npm run build` (pass, for the tag change), `./scripts/check-agent-harness.sh`. **Not run:** the live service on vertex, `-race`, `npm run test:visual`.

**A4 code step 1 (branch `feature-builder-a4-grants-code`, stacked on the ADR branch, uncommitted):** `core/tools/grants.go` (`GrantRules.CheckGrant`, `CheckAccess`, test-first in `grants_test.go`): refuses the root, the home folder and its parents, key places, the service's data, links into them and blocked names; **A4 code is built (branch `feature-builder-a4-grants-code`, uncommitted):** see the learnings line of 2026-11-30 (`docs/learnings/guardrails.md`) for what is in; SPEC-006 §5 is updated; ADR-0094 is accepted. **Left for A4:** run on vertex (Linux Landlock with a real `read` and `write` grant, the move on a real config, the step-up prompt in the UI); `npm run test:visual` (baselines for the new panel); the grants panel on the global settings page is not built on purpose (grants are per workspace). **Git trap:** this branch carries 99d67b85 but `main` has the squash 963dc664; recreate from `origin/main` before a PR (owner to say). **A4 (docs, PR #336):** ADR-0094 and the III.3 text; no code. After the owner merges them: one `[{path, mode}]` list for file tools and terminal, exclusions in code, step-up for every widening including "Allow and remember", the no-tool-call-widens test, and a one-time move of existing entries (open question 1 in the ADR). **A5 slice 1 (v0.149.0, merged):** `host_check` tool (`core/netaudit/hostchecktool`, `netfindings` category) over `HostWatcher.Check` (`core/netaudit/hostwatch.go`), which shares `take` with `Look`. Read-only: never writes the baseline, never learns a list, skips the integrity pass and says so (`IntegritySkipped`), says ports with no stored starting point are unchecked, and with no first look returns `ErrNoHostBaseline` ("nothing was checked"). Offered only in attended chat where an audit exists (`Module.Available`/`Fix`; wired in `app/netaudit.go`). Findings and host text sit inside the untrusted-data fence; 25 listed, the cut stated. Tests: `netaudit/hostcheck_test.go`, `hostchecktool/hostchecktool_test.go`, `app/hostcheck_tool_test.go`. **A1 (c) and (d) answered** in the design doc: the macOS probe shows indirect paths escape the parser, so G5 does not close it. **Checks run:** `cd backend && go build ./... && go test ./...` (pass), `go run ./tools/check-complexity/` (no new violation), `go vet` on the touched packages. **Not run:** the live service on vertex, `-race`, the Linux probe, frontend (untouched).

## What is left, in order

1. **G5 is OPEN, deferred by the owner to A4; the probe changes its footing:** removing bash/sh/python3 does not stop a path built at run time (see the design, A1 (d)). Show the owner the table before A4.
2. **A3 slice 2, needs the owner:** (a) a settings control to switch a profile on or off. Turning one **on** is a widening (G2) and needs the passphrase step-up the decoys and router-log switches use (`DecoysEnabled` in `models/netaudit_config.go` and its handler); turning one off needs none. Until then `profiles_off` is set by editing the file. (b) The **vetted-script list**: Shares, Web server look and TLS look all need scripts, and G3 says the owner reviews the list before any script beyond `CheckScriptNames` is allowed. No profile was added for them. (c) Whether to rename the tool argument `mode` to `profile`.
3. **A5 leftovers:** start an audit on demand (route or tool: not read); the Agents secrets pass as a tool (`core/agentwatch/scan.go`, no root); the Linux probe on vertex (needs the owner's okay); how the passphrase is asked mid-chat.
4. **A2 leftovers:** tools hidden by a gate or network scope; stack tools. **A4** granted folders (ADR first; owner accepts it before code; unify `FileSystem.AllowedPaths` and `AllowedExternalPaths`, `models/config.go:324`). **A5** host checks as tools. **A6** draft and request log. **A7** assistant cards, capability panel, Automations page: mocks and sign-off first. **A8** docs.

## Traps found

- `ErrNoHostBaseline` fires only when the stored first look has neither listeners nor files; on a computer where neither is ever recorded the message "the next audit run takes it" would stay true forever. Not seen in practice (Linux records ports, every system records startup files), but if a platform appears with neither, change the wording.
- `host_check` is hidden in a connector chat (`OriginConnector`) as well as in an unattended run: the answer names accounts, paths and ports.
- A quick check and an audit `Look` share `take`: anything added to `take` must say what a quick check does with it (write nothing, learn nothing).

- `stacks/newsroom` is not in `go.work`: use `cd stacks/newsroom && GOWORK=off go test ./...`.
- `FileSystem.AllowedPaths` and the terminal's `AllowedExternalPaths` are two lists.
- III.3 says "strictly jailed"; the code allows configured extra folders: the ADR reconciles, not bypasses.
- The harness check fails if an open plan is not linked from a `docs/subsystems/` hub.
- The model never supplies an nmap flag; keep it so (`nmap/argv.go` header). A profile is a mode-table row; nothing at run time adds one.
- A fresh worktree has no `node_modules`: `npm ci` in `frontend/` first. The built `frontend_dist/index.html` is tracked and must be committed with frontend changes.
- Tool ids in the examples are confirmed only for `network_scan`, `network_findings`, `radio_digest`, `get_network_info`, `fetch_url`, `execute_terminal_command`, file tools, reminders, Newsroom follow/list.

## First file to open

`docs/PLANS/cross-cutting/feature-builder-tier-a-design.md` (A1 findings and the A3 row), then `core/netaudit/mode.go`; load `task-planning` and read `.agents/rules/go-staff-engineer.md`.
