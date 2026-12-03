---
status: approved
date: 2026-11-29
last_reviewed: 2026-12-03
related_specs: [SPEC-007, SPEC-003, SPEC-006, SPEC-009, SPEC-001]
constitution_references: [I.1, II.3, III.2, III.3, IV.6, V.2]
related_plans: [feature-builder-plugins.md, feature-builder-examples.md, ../automation/chat-to-automation.md, ../automation/playbook-library-management.md, ../assistant-ui/assistant-automation-workbench-layout.md, sandbox-and-egress-residuals.md]
evidence: A1 added 2026-11-29 (see A1 findings). Read 2026-11-29 - CONSTITUTION II.3 and III.3 (quoted below), backend/internal/core/tools/manifests/{terminal,netaudit,netfindings,network,filesystem,automation}.json, backend/models/config.go (FileSystemGuardrailsConfig, TerminalGuardrailsConfig), backend/models/workspace.go, backend/models/notify.go, backend/models/templates.go, backend/internal/core/assistant/guardrails/remember.go, backend/internal/core/toolregistry/registry.go:385-400, backend/internal/core/tools/terminal.go:340-380, backend/data/templates/network_audit*.md, stacks/sdk/manifest.go. NOT read or run: where scan ranges are stored, the terminal sandbox in practice, the host checks' privilege needs, the Approval UI. Nothing was built.
---

# Tier A design: an assistant that can do things, say what it can and cannot do, and ask for more

**Status:** approved 2026-11-29: the owner reviewed the rewrite and answered "yes" to G1 to G5 and to starting A1 (decisions below). A1 to A7 are built and merged (#356 last), and A8 docs are written with each PR; the owner's checks are in [`feature-builder-tier-a-handoff-2026-12-02.md`](feature-builder-tier-a-handoff-2026-12-02.md). The first version was drafts-of-automations only and missed the point.
Worked examples: [`feature-builder-examples.md`](feature-builder-examples.md). Parent plan: [`feature-builder-plugins.md`](feature-builder-plugins.md) (Tier A approved; Tier D gated).

## What the owner wants

Asking the assistant to *do* things and to *set things up*: scan an address, check shares, scan this computer for weaknesses, find something on disk, check Bitcoin at
8 pm every day. More powerful than "write me a draft". The user must be able to **see what they can and cannot do** (which scans exist, which folders the assistant
may touch) and **grant more from the assistant screen**. Automations are a side benefit. Tier D (the assistant builds a plugin or a panel) is postponed.

## The principle (decides every design question)

> The assistant uses what has been **granted**, and it can **ask** for more. **Only the owner grants more, by pressing a button the model cannot press.**
> Narrowing may be done from chat; widening always needs the owner's click, and the strong kinds need the passphrase (step-up).

Why: prompt injection. A fetched page or a scan banner that says "grant read-write" must never become a tool call that widens access. So: no tool grants anything;
a grant is a UI action with a preview of exactly what changes (the existing "Allow and remember" pattern already works this way).

## What exists today (verified 2026-11-29) and what it means

| Fact | Source | Consequence |
|---|---|---|
| **No `nmap` in the terminal allow-list.** It allows ls, find, grep, cat, du, df, curl, wget, git, python, python3, node, go, pip, bash, sh and a few more; blocks `sudo`, `ssh`, `rm /`, `passwd` | `manifests/terminal.json` | Raw nmap from chat is not available. See the boundary finding below |
| **`network_scan`** is the scan tool: targets (IP, CIDR, range, device name), modes `discover`, `ports`, `services`, `checks`, optional ports, `thorough`; only inside the operator's declared scan ranges; `checks` runs "a short fixed list of safe checks"; services need nmap installed | `manifests/netaudit.json` | Already the "profile" idea in embryo: a closed set of modes with arguments built in code |
| Read tools: `network_findings` (latest audit), `radio_digest`, `get_network_info`, `fetch_url`, search, reminders, Newsroom follow/list, send to a connector, delegate, memory, workspace file tools | manifests, stack ToolSpecs | The assistant can do these now |
| **No tool creates an automation, a dashboard card, or a weather read** | manifests (no such tool found) | New tools needed |
| **"Allow and remember" exists.** A blocked step shows an approval whose lines say exactly what will change ("Allow the command: x", "Allow the path: p", "Stop blocking the domain: h") and saves it to the workspace's guardrails; the prompt and the save use one plan | `guardrails/remember.go` | Interactive setup from the assistant is **already a pattern**; extend it, do not invent one |
| **Folders outside the workspace are already configurable.** The file tools allow the workspace plus `FileSystem.AllowedPaths` (and `ReadOnly`, `AllowedExtensions`, `BlockedFilenames`) | `toolregistry/registry.go:385-400`, `models/config.go` | "Granted folders" is mostly UX and consistency, not a new mechanism |
| **Two separate path lists.** The terminal has its own `AllowedExternalPaths` | `terminal.go:207,468`, `models/config.go` | File tools and the terminal can disagree about a folder: unify |
| **The law says "strictly jailed to the workspace"** (III.3); the code allows configured extra paths | CONSTITUTION III.3 vs the code above | A gap between law and code: needs an ADR or an amendment (decision G1) |
| The terminal checks absolute paths **in the command text** and parses chained commands; but the allow-list includes `bash`, `sh`, `python3`, `curl`, `pip`. macOS has **no per-workspace file jail**; Linux uses Landlock | `terminal.go:340-380`; `sandbox-and-egress-residuals.md` S10a | **Finding, not verified by running:** a script started from the terminal may reach more than the command text shows, so on macOS the "granted folders" list is a rule the parser applies, not an OS wall. The can/cannot page must say what is *enforced*, per platform |
| Triggers: cron, interval, manual. Notify: connector, dedup, send-empty. `SkipIfBusy`, `Journal`, `AllowedTools`, `NetworkGrant` | `models/workspace.go`, `notify.go` | The automation side needs nothing new |
| **Playbooks** (`backend/data/templates/`) carry Schedule, Network, Checks, Known vulnerabilities, Ports, Targets, Depth, Window; `network-audit` is nightly 02:00 | `models/templates.go`, template files | Starter recipes already exist; the nightly audit is one |
| ADR-0089: a stack's page is for setup; reading is on the dashboard | ADR-0089 | Setup cards in the assistant link to the stack page for the full setup |

**Law quoted (CONSTITUTION.md).** II.3: *"All execution of untrusted code (scripts, binaries, WASM) must occur within the verified `Sandboxing` subsystem. No raw `os/exec` calls are allowed for agent-triggered work."* III.3: *"File system access for agents must be strictly jailed to the assigned workspace directory using `IsSecurePath`. The system root is never a valid target for agentic I/O. Terminal commands must be validated using segment-aware parsing…"*

## The five capabilities

### 1. One capability catalog, shown to the model and to the owner

Built by code from: core tool manifests, stack ToolSpecs and modules, MCP tools, connectors, triggers, scan profiles, granted folders and playbooks. Each entry: what it does,
what it sends (nothing, lan, internet, message, listens), step-up needed, trust (Ask pauses an unattended run), what it needs, and **available now** with the fix and a link. Used three ways:
- **Model's tool list**: ids and one line each (small windows), schemas on demand; privileges come from the catalog, never from the model.
- **A `capabilities` tool**: "what scans can I run?" is answered from the same data.
- **A "What I can do" panel** in the assistant and a page the owner can read: scans, folders, tools, connectors, what is blocked and how to unblock it.

### 2. Scan profiles ("what nmap can I run")

A profile is a **named scan with arguments built in code**, shipped in the service, never written by the owner or the model. The owner switches profiles on or off and sets
parameters from closed sets: targets (inside the allowed ranges), a named port set, a depth. Candidates, to be vetted one by one (not yet vetted): *Quick look* (which addresses
answer), *Open ports*, *Services and versions*, *Safe weak-settings checks* (the existing `checks` mode), *Shares* (anonymous SMB/FTP/NFS checks; no listing of contents),
*Web server look*, *TLS look* (exists inside the deep check). Scripts come only from a vetted list: exclude the intrusive, brute-force, DoS and exploit categories, and vet the
mixed `vuln` category script by script. **No free-form flags.** The profile list *is* the answer to "which nmap commands can I run", and the panel shows it with a one-line
purpose each. Adding a profile is normal development with review, not something the assistant does.

### 3. Granted folders ("let the assistant look here")

One list for the file tools **and** the terminal, per folder read-only or read-write, set from a button not from chat. Fixed exclusions that cannot be granted: the service's own
data and secrets folders, `~/.ssh`, keychains, the system root. The panel shows each folder with its mode and whether the OS enforces it on this machine (Linux) or the rule
only does (macOS). Needs decision G1 and the terminal finding above.

### 4. Host and disk checks as chat tools

The service already has host checks (package integrity and flaws for Ubuntu, a macOS host look, the Agents secrets pass over a folder). Whether each can run on demand,
what it needs (root, the privileged helper, step-up) is **not yet read**; step 1 of A1 is that read. In chat (attended) step-up can work; in an automation it cannot.

### 5. Do it now, then offer to schedule

"Scan 192.168.1.50" runs now. The assistant then offers "every night?" and returns a **draft** (automation, watch or reminder; a watch for following a topic, a reminder for a plain
time). A draft writes nothing; Save is the owner's. Triggers stay cron, interval, manual; "when X happens" is approximated with a schedule and says so.

## How setup works in the assistant

- **Setup card** when something is missing: "I need to scan 10.0.0.0/24. It is outside your scan ranges." **[Grant for this network (passphrase)]** **[Open Settings]**. The card shows exactly what changes (as "Allow and remember" does).
- **Capability panel** and suggestion chips ("Scan a device", "Check shares", "Look for exposed services", "Find a file in a granted folder"), each marked available or blocked with its fix.
- **Narrowing from chat** ("stop scanning that network", "make this folder read-only") is allowed; the assistant calls a narrowing action that cannot widen.
- Full setup stays on the stack's page (ADR-0089); the card links to it. Today these settings live in Settings tabs (e.g. `GuardrailSettings.vue`), not in chat; scan ranges: **location not found in the code I read**, to be cited in A1 step 1.

## Phases (A0 is this document)

A1. **Read and ground** (no code): where scan ranges and profiles' arguments live; host checks' privilege; the terminal's real boundary per platform (can `python3 -c` or `find` reach outside the grant on macOS? on Linux?); the Approval UI. *Accept:* findings recorded here and in the learnings ledger; the can/cannot page text drafted from what is enforced.
A2. **Catalog and `capabilities` tool**, pure and table-tested. *Accept:* a fixture with Network on and Radio off shows Radio entries unavailable with the right fix; a draft naming an unknown tool is rejected.
A3. **Scan profiles**: the closed set, the owner's on/off and parameters, the `network_scan` extension, escape tests (a flag, a script name or a target outside the ranges is refused).
A4. **Granted folders**: one list for file tools and the terminal, read-only per folder, exclusions, ADR for G1. *Accept:* the file tools and the terminal agree on every test path; excluded paths refused.
A5. **Host and disk checks as tools**, as far as A1 shows they can run attended.
A6. **Draft and schedule**: `propose_feature` (name to confirm) returns a draft card; request log of what could not be served (the Tier D evidence).
A7. **Assistant UI**: setup cards, capability panel, chips (SPEC-003 change: mocks and the owner's sign-off first). **Automations page** grouped by area and by need (Needs you, Failing, Running, Quiet collapsed), mocks first, reconciled with the workbench plan.
A8. **Docs:** SPECs, hubs, ADRs, learnings.

## Decisions (owner, 2026-11-29: "all yes", each as recommended)

| # | Decision | Answer | Consequence for the work |
|---|---|---|---|
| G1 | Folders outside the workspace | **Amend III.3** with an ADR: the workspace plus folders the owner grants, never the system root or secrets; granted, listed, read-only by default | A4 writes the ADR and the amendment text first; the owner accepts the ADR before code |
| G2 | Passphrase for grants | **Yes for widening** (new scan range, folder, read-write, profile on, tool trust); none to narrow | Every widening is a UI action with a preview and step-up; a test proves no tool call widens anything |
| G3 | Profile contents | **Shipped in code and reviewed**; the vetted-script list gets the owner's review before any `vuln`-category script is allowed | A3 ships profiles without scripts first; scripts come as a reviewed list |
| G4 | Host checks that need root or the helper | **Attended only** (chat with step-up), never in an automation | A5 marks them "needs you at run time"; drafts exclude them |
| G5 | `bash`, `sh`, `python3` in the terminal allow-list | **DECIDED 2026-11-30 (ADR-0094): keep `bash`, `sh` and `python3` and say the reach plainly; removing them would not close the run-time-path hole.** (Was open, owner deferred 2026-11-29.) Options: remove them for chats with granted folders; keep them with a warning; keep them with per-run approval. Recommended: state the reach plainly on the can/cannot page, and remove them from the default allow-list for chats that have granted folders** | A behavior change: A1 first measures what breaks (which tasks need them); A4 makes the change behind a test and a changelog line. If A1 shows it breaks normal work, stop and ask the owner before shipping |
| T1 | Per-stack automation settings | No generic field yet (SPEC-007 contract change needs its own ADR) | Radio and others use tools plus a task file until a real need shows |
| T2 | Recipes in the SDK manifest | Playbooks in the core for now | |
| T4 | Ask-trust tools (MCP) in unattended runs | The draft says so; "promote to allow" is a separate step | |
| A1 | Start A1 (read and ground)? | **Yes** | See the handoff |

## A1 findings (read 2026-11-29, no code run, no probe run)

| Q | Answer (evidence) | Consequence |
|---|---|---|
| (a) Scan ranges | Stored as `ScanRanges []string` (CIDR blocks) in the network audit config, `backend/models/netaudit_config.go:6-8` (yaml `scan_ranges`); read through `backend/internal/core/netaudit/scope.go:71` into `scanscope.PolicyFromCIDRs`. `platform/scanscope/scanscope.go` authorises every target (address, range, CIDR, name resolved in process) before an engine sees it; typed refusals `ErrScanningOff`, `ErrNotScannable` (public, CGNAT, IPv6), `ErrOutOfScope`, `ErrTooManyHosts`; cap `DefaultMaxHosts` 1024. Empty list means scanning is off | Widening a range is a write to this one list; the setup card's grant button writes it (step-up). Public and IPv6 targets can never be granted: say so on the can/cannot page |
| (b) Checks list | `netaudit.ModeChecks` (`core/netaudit/mode.go:18`) = services, then reviewed nmap scripts by name; argv comes only from `modeFlags` and `scriptFlags` in `core/netaudit/nmap/argv.go:74-105` ("The model never supplies a flag"). Modes are a closed table with a description and `NeedsNmap` (`mode.go:40`) | **A3 is smaller than planned:** scan profiles already exist as modes plus a reviewed script list. A profile = a new row in the mode table plus a vetted script list, no new mechanism. Recheck uses the same path (`recheck.go:86`) |
| (c) Host checks | Privilege and persistence checks (`host_preload`, `host_extra_root`, `host_new_login_account`, `host_new_admin`, `host_new_kernel_module`, `host_new_setid`) are **Linux only** and compare with the audit's first look (`core/netaudit/hostprivilege.go:12-24`). Root-needing actions go through the privileged helper: the operator turns catalogue ids on in `HelperActions`, only the step-up route `PUT /admin/api/host` changes it, and the helper's own root-owned list is the third gate (`models/host_settings.go:73-76`). Ubuntu OVAL: `core/vulndata/ubuntuoval`. Secrets pass: `core/agentwatch/scan.go`, Agents stack `watch.go` | **Not read:** which of these can run on demand rather than inside an audit run, and each one's exact root need. A5 starts there |
| (d) Terminal boundary | Layers: allow-list of command names, `checkPathSecurity` on absolute paths and `..` in the command text (`core/tools/terminal.go:340-400`), and `validateShellLaunchers` which re-validates `bash -c 'x'` and `eval` programs with the full pipeline and **refuses** a launcher whose program is stdin, a non-literal, or (not checked here) a script file (`core/tools/shell_launchers.go:35-70`). OS jail: Landlock on Linux; **macOS has none** (`sandbox-and-egress-residuals.md` S10a; `HostSandboxingConfig.Filesystem` comment names seatbelt). `python3` and `node` have no such parser | The "granted folders" list is enforced by the parser on both systems and by the OS only on Linux. `python3 -c`, `node -e` and a script file the agent wrote are **outside the parser's sight**: the can/cannot page must say so. **Probe not run** (needs the owner's okay) |
| (e) G5 impact | `bash` and `sh` are in the default allow-list (`manifests/terminal.json`) and `python3`, `node`, `pip`, `curl` too. Found in use: `data/templates/smoke-test.md:47` (`sh`), `sandbox-conformance-probe.md:124` (`python3 -c` DNS probe), tests in `core/tools/terminal*_test.go`. Shell launchers are already validated, so removing `bash`/`sh` mostly costs convenience; removing `python3` breaks the conformance probe and any task that runs a script | **G5 does not break the shipped playbooks except two:** smoke-test and the conformance probe. A4 must change both templates, or keep the launchers when no granted folder exists. Owner checkpoint: confirm that removing `python3` is wanted, since it also blocks "run a small script" tasks |
| (f) Approval UI | `frontend/src/components/common/chat/GuardrailBanner.vue`: a blocked step shows tool, reason, category and the lines "Allow and remember will, for this workspace:" (`decision.remember`, text only, derived from the model's command); `submit(allow, persist)` is the one place a decision is sent. Step-up is a server flag (`StepUp` on a stack route, `AccessStepUp` in `stacks/sdk/manifest.go:58,82`) and the passphrase prompt is in the auth flow (`internal/app/auth.go`) | The setup card extends this banner (a second payload kind with preview lines and a step-up button); the model cannot press it. Not read: how the front end asks for the passphrase mid-chat |

**A1 (c), read 2026-11-30 (no code run).** The host look is `HostWatcher.Look` (`HostWatcher.Look`, `core/netaudit/hostwatch.go`): it reads files and tables the **service's own account** can read, starts no program, needs **no root and no helper** (what it cannot read it counts as `Unreadable`, `ModulesUnread`, `SetIDIncomplete` and states in the report). It has **one caller**, `RunReporter.addHost` (`RunReporter.addHost`, `runreporter.go`), so it runs only inside an audit run; no tool or route calls it alone. Three things matter for A5: (1) a look **writes the baseline** when it learns or sees a change (`hostwatch.go:349`), so an on-demand look from chat is not read-only and must not be run unattended or twice in a burst without that being intended; (2) the package-integrity pass is slow and bounded by `PackagesBudget` (`app/netaudit.go:333`), so a chat call needs a short budget or must skip it; (3) its findings already reach chat after the next audit through `network_findings`. Root-needing actions (e.g. `capture_host`) are separate: helper catalogue ids the operator turned on, a step-up route, rate-limited (`catalog/host.go`), none is a "check". Linux-only: accounts, kernel modules, raised-rights programs; macOS reports "not checked". **Not read:** whether an audit can be started on demand today (route or tool), and the Agents secrets pass (`core/agentwatch/scan.go`), which scans workspace folders and has no root need.

**A1 (d) probe, run 2026-11-30 on macOS (the owner approved it).** A throwaway Go test (deleted, not committed) called `ValidateTerminalCommand` (the function the guardrail gate calls, `guardrails.go:374`) with the **shipped default guardrails** (`tools.GetDefaultGuardrails()`: the manifest's allow-list including `bash`, `sh`, `python3`, `node`; blocked patterns `rm\s+/`, `sudo\s+`, `ssh\s+`, `passwd`; the 21 default blocked filenames), then `ExecuteCommand` when it passed. A first run with a hand-built config gave the same table; the run below is the defaults one. A sentinel file sat in a temp folder outside the workspace; the only files inside the workspace were ones the file tools can write. Result:

| Command | Validator | Sentinel read |
|---|---|---|
| `cat <abs path>`, `find <abs dir>`, `cat ../../..<abs>`, `bash -c 'cat <abs>'` | refused | no |
| `cat $(cat p.txt)` and the backtick form (p.txt holds the path) | **passed** | **yes** |
| `python3 -c` with a literal path, a path read from p.txt, or a path built with `chr()` | **passed** | **yes** |
| `python3 s.py` and `bash s.sh` (script written in the workspace) | **passed** | **yes** |
| `bash -c 'cat $(cat p.txt)'`, `sh -c` the same, `node -e` reading p.txt | **passed** | **yes** |

**Consequence:** on macOS the granted-folders rule is a parser rule for *literal* paths only. A path that arrives at run time (command substitution, a file, a script) is not seen, and **removing `bash`, `sh` and `python3` (G5) would not close it**: plain `cat $(cat p.txt)` passes. G5 therefore cannot be justified as a jail fix; the can/cannot page must say a macOS folder list is advisory against a determined command. Not run: Linux (Landlock is the real wall there; `sandbox-and-egress-residuals.md` S10a), the live guardrail engine's extra `blockedFilenames` (a literal secret name such as `id_rsa` may still be caught), and anything under a real workspace root.

**Linux probe, run 2026-12-01 on vertex (the owner approved it):** all four run-time-path reads (`wc -c $(cat p.txt)`, `python3 -c`, `bash -c`, a script file) of a file outside the workspace and every grant were refused with "Permission denied": Landlock holds on Linux. **Still open after A1:** the passphrase prompt in a chat. (The on-demand audit start is built as `audit_start`; the Agents secrets pass as a tool is `agent_secrets_check`.) The macOS probe answers the part A4 needs.

## Risks

A grant path the model can reach (prompt injection): the principle and a test that no tool call widens anything. A catalog too big for a small window: names plus one line. A profile with a risky script: vetted lists and escape tests. A can/cannot page that describes the manifest instead of what is enforced: A1 reads the enforcement. Law and code disagreeing (III.3): G1.

## Remaining Work

**2026-12-02 (v0.156.0, SPEC-003 2.100):** the A2 gap is closed (the `capabilities` tool lists what the chat's model is shown, with
the guardrail fix for a hidden tool and the MCP, stack and `delegate` tools), and A6's "Change it" is built (the form opens with the
draft; an automation's tool limit now survives an edit, pitfall 83). Model-picked next steps (ADR-0095) are merged and checked live.
Nothing in Tier A is left to build. #356 is merged and the three decisions are built. What remains is the owner's vertex checks and G3, listed in
[the handoff](feature-builder-tier-a-handoff-2026-12-02.md). The history below is kept as it was written.

**A1 done; A2 built 2026-11-29** (branch `feature-builder-a2-catalog`): `core/capabilities` (Build, Check, Render), `LocalToolRegistry.Offers`, `Module.Fix`, and the read-only `capabilities` tool (category `system`). **A2 gaps:** tools hidden by a guardrail gate or run network scope, by a profile, or offered by a stack at run time still show as available; no catalog of scan profiles, folders or connectors yet (those arrive with A3, A4); the A7 panel follows what the chat is shown, the `capabilities` tool does not yet. `Check` is ready for A6 drafts. **G5 is open** (owner deferred to A4). **A3 slice 1 built 2026-11-30** (branch `newsroom-multi-tag-input`): `netaudit.Profiles`, `profiles_off`, `Service.WithProfileGate`, profiles in the `capabilities` tool; no new scan and no script; the toggle control (step-up) and the script list wait on the owner. Next: A4 (ADR for III.3 first), A5 to A8. **A5 slice 1 built 2026-11-30** (branch `feature-builder-a5-host-look`, v0.149.0): `host_check` (`core/netaudit/hostchecktool`) over `HostWatcher.Check`: read-only, no learning, no integrity pass, attended chat only (G4), with no first look it says nothing was checked. Left for A5: starting an audit on demand and the macOS/Linux terminal probe (still not run). **A4 built and merged** (#336 ADR-0094 accepted, #337 granted folders v0.150.0, then the grant-home fix after the live check on vertex). **A5** `host_check` (#335) and `agent_secrets_check` (#338) merged. **A7 first slice built 2026-11-30** (branch `feature-builder-assistant-screen`, uncommitted): the capability panel (`GET /admin/api/capabilities`), `/can`, the capability home and the quiet phone; the in-chat setup card is next ([plan](../assistant-ui/feature-builder-assistant-screen.md)). See [the handoff](feature-builder-tier-a-handoff-2026-12-02.md). **A6 slice 1 built 2026-12-01** (branch `feature-builder-a6-draft`, uncommitted): the tool is `draft_setup` (owner's choice of name), `capabilities.NewDraft` checks a draft against what an unattended run is offered (`Offers` under `WithUnattendedRun`, so chat-only tools such as `host_check` and the reminders are refused with their fix) and the scheduler's own trigger check; an event wording is kept as a note ("runs on a schedule, not when ..."). **Later the same day:** the draft card with Save (`draft_ready` event, `DraftCard`), the name rule, the request log (counts per tool and kind, shown folded in the capability sheet) and the plain-error fix are built (SPEC discovery-panel 2.90). Dropped on a small window (`toolpolicy.KeptOnSmallWindow`): its schema pushed the 8K first-request test 4% over. **A3 slice 2 built later the same day:** the scan-type switches with the passphrase for turning one on (SPEC-003 2.91). Left for A6: "Change it" on the card (the editor cannot take a pre-filled draft); the guardrail and profile follow-ups are built (SPEC-003 2.92); reminder and watch drafts are not wanted (`schedule_reminder` exists).
