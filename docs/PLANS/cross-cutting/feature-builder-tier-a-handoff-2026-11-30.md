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

**Status:** partial. The design is approved (G1 to G5). A1, A2, A4, A5, the first slice of A3, A7 and the first slice of A6 are built.

## Branch and commit state

- Merged: #331 (docs, A1), #332 (A2), #333 (Mastodon account), #334 (several tags and A3 slice 1, v0.148.0), #335 (A5 host_check, v0.149.0), #336 (A4 ADR-0094, docs), #337 (A4 granted folders, v0.150.0), #338 (A5 `agent_secrets_check`), #339 (workspace-dependent tools in the tool list), and the grant-home fix (the grant check protected the service's home, not the owner's; read-grant refusal says why).
- Also merged: the A7 slices (#342 capability slice review fixes, #344 folder setup card, #345 setup card retry, #346 granted folders, the run's model, the round phone composer).
- Branch `feature-builder-a6-draft`, **PR #347** (pushed, not merged): `draft_setup`, the draft card with Save, the request log in the capability sheet, the scan-type switches (A3 slice 2), the panel per agent profile and the guardrail-aware draft check (SPEC-003 2.90 to 2.92). The tree also holds the owner's own uncommitted memory-plan docs (`docs/subsystems/memory.md`, `docs/PLANS/memory/memory-recall-and-dream-plan.md`, their part of `docs/PLANS/README.md`): keep them out of the commit. The built `frontend_dist/index.html` is part of it. Checks run: `go build`, `go test -count=1 ./...`, `check-complexity`, `npm test`, `npm run build`, the harness check, `e2e/assistant*` visual specs. **Not run:** the live service on vertex, the full `-race`. The full `npm run test:visual` had 21 failures in specs this change does not touch (design, models, newsroom-briefs; whole-page text diffs), not compared with a clean `main`.
- A stash named `stale-newsroom-x-search-source-2026-11-30` may still hold old copies of work already on `main`; drop it when you agree.

## What is built

**A2** as before (`core/capabilities`, `LocalToolRegistry.Offers`, `Module.Fix`, tool `capabilities`).
**A3, slice 1 (no new scan, no script):** `netaudit.Profiles` (`core/netaudit/mode.go`) = the four ordinary modes (discover, ports, services, checks) as named profiles with a label, a purpose and what each sends (checks: the count of reviewed scripts, from `CheckScriptNames`). `models.NetauditConfig.ProfilesOff` (`profiles_off` in the netaudit settings file; empty = all on). `Scope.ProfileOn` reads it per call; `Service.WithProfileGate` refuses a profile that is off with `ErrProfileOff` before the authorizer or the engine (chat, scheduled audit and recheck all pass through `Scan`); `scantool.explain` turns it into `ErrToolUnavailable` so the loop stops retrying. The `capabilities` tool lists the profiles after the tools (`capabilities.RenderProfiles`, wired by `app/scanprofiles.go`), the off ones with the fix. Escape tests added: a flag, a script name, two modes or a capitalised name in the mode field is refused (`scan_test.go`); the existing ones (`argv_test.go`: no flag from a request, no script name from a request, ports never a flag) still pass. **`mode` stays the tool argument**; renaming it to "profile" would change the public tool and needs the owner.
Checks run: `cd backend && go build ./... && go test ./...` (pass), `go run ./tools/check-complexity/` (no new violation), `cd frontend && npm test` and `npm run build` (pass, for the tag change), `./scripts/check-agent-harness.sh`. **Not run:** the live service on vertex, `-race`, `npm run test:visual`.

**A4, granted folders (v0.150.0, merged #337; ADR-0094 accepted, #336):** one `[{path, mode}]` list per workspace for the file tools and the terminal (`core/tools/grants.go`: `GrantRules.CheckGrant`, `CheckAccess`; refuses the root, the home folder and its parents, key places, the service's data, links into them and blocked names), step-up for every widening, a separate route that only narrows, a one-time move of the two older lists, SPEC-006 §5. Checked live on vertex 2026-11-30 (`docs/learnings/platform.md`, `guardrails.md`): a read grant lists and reads, `write_file` is refused, `~/.ssh` is refused, a shell that builds the path at run time reads but cannot write. The live check found the grant check protected the service's home rather than the owner's; fixed and confirmed by the owner. **A5, `host_check` (v0.149.0, #335):** over `HostWatcher.Check` (`core/netaudit/hostwatch.go`, shares `take` with `Look`). Read-only: never writes the baseline, never learns a list, skips the integrity pass and says so (`IntegritySkipped`), says ports with no stored starting point are unchecked, and with no first look returns `ErrNoHostBaseline` ("nothing was checked"). Attended chat where an audit exists only (`Module.Available`/`Fix`; `app/netaudit.go`). Findings and host text sit inside the untrusted-data fence; 25 listed, the cut stated. **A5, `agent_secrets_check` (#338):** `core/agentwatch/secretstool` over `agentwatch.Scanner.ScanWorkspace`: the run's own workspace only, place and kind only (the value never leaves the file), places inside the untrusted-data fence, the limits (1 MiB, no hidden folders, node_modules or links, 5000 files) said every time, an empty list worded as "does not prove there is none"; attended chat only. **A1 (c) and (d) answered** in the design doc: the macOS probe shows indirect paths escape the parser, so G5 does not close it. **A7, first slice (this branch):** the capability panel and `/can`, the capability home, the quiet phone, the External-access tag fix: see [the plan](../assistant-ui/feature-builder-assistant-screen.md) for what was checked. **Not run for any of it:** `-race`, the Linux terminal probe.

## What is left, in order

0. **A7, next:** the setup card for a scan range and for a granted folder are built (SPEC discovery-panel 2.86, 2.87; both merged, #344). Branch `feature-builder-card-checks` (uncommitted): the scan card was checked live on vertex by the owner (the retry button now drops the card), the folder card has a visual spec and its preview route was checked on vertex, but the card itself is not yet seen live. Left: the owner looking at the folder card in the browser; a card is live-only (not restored after a reload); the panel per selected agent profile. **Owner decided:** the passphrase is asked in the chat; `mode` stays; the folder offered is the existing folder found on disk, live-only cards are fine for now.

1. **G5 is closed (ADR-0094, 2026-11-30):** `bash`, `sh` and `python3` stay and the reach is stated plainly. The Linux probe (2026-12-01, vertex) confirmed Landlock refuses every run-time-path read.
2. **A3 slice 2: (a) is built** (the switch card and the step-up, SPEC-003 2.91; branch `feature-builder-a6-draft`). Still open: (b) below; (c) is settled. **Was: needs the owner:** (a) a settings control to switch a profile on or off. Turning one **on** is a widening (G2) and needs the passphrase step-up the decoys and router-log switches use (`DecoysEnabled` in `models/netaudit_config.go` and its handler); turning one off needs none. Until then `profiles_off` is set by editing the file. (b) **The vetted-script list is mostly done:** the checks profile already runs 13 reviewed nmap scripts by name (`checkTable` in `core/netaudit/checks.go`: SMB v1 and signing, NFS exports, FTP anonymous, VNC, Redis, memcached, MongoDB, MQTT, SSH algorithms and host key, RDP NLA, certificate) and the operator-started deep check two more (`deepTable`: `ssl-enum-ciphers`, `ssh-auth-methods`); web and certificate looks are the Network stack's web sensor, not nmap scripts. G3 asks the owner to review any script *beyond* those; none is proposed yet, so there is nothing to approve until one is wanted. (c) is settled: the owner decided `mode` stays.
3. **A5 leftovers:** how the passphrase is asked mid-chat. **Built 2026-12-01 (uncommitted on `feature-builder-a6-draft`, after PR #347):** `audit_start` (start an audit now), the Automations page grouped by need, two reviewed nmap scripts (`sslv2`, `ssl-heartbleed`: the owner said go ahead, and this is the owner's G3 list to look over), and the other mock folders deleted. **Not done:** `-race`, the full visual suite, a live check of `audit_start` in a chat on vertex, a look at the grouped Automations page in a browser.
4. **A2 leftover:** the `capabilities` tool still lists a tool hidden by a guardrail or a network scope as available (the A7 panel follows what the chat is shown); stack tools. **A6 first slice is built** (branch `feature-builder-a6-draft`, uncommitted: `draft_setup`, the draft card with Save, the request log; SPEC discovery-panel 2.90); the request log shows folded in the capability sheet; left for it: "Change it" (the editor cannot take a pre-filled draft), the Automations page grouped by need (needs a mock and your sign-off). **A7** the Automations page grouped by need (mocks first). **A8** docs.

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
