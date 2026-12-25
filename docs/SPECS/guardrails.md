---
id: SPEC-006
title: Guardrail Engine
version: "1.19"
status: stable
last_updated: 2026-12-25
constitution_references: [II.3]
related_specs: [SPEC-001]
supersedes:
---

# SPEC: Guardrail Engine

## Changelog

- **1.19 (2026-12-25)** — **An agent cannot reach the service's own port, and its shell can be held to the egress proxy (proposed; in force when the owner merges the pull request that carries this text; ADR-0187).** The network tools and the proxy refuse the port on the computer's own addresses, and a shell with its network on is refused it on any. New host setting `sandboxing.egress_only`, off by default. `Effective` gains `shell_ports`. Item 9 in II.7.
- **1.18 (2026-12-25)** — **No child gets the service's own keys.** The master key and where it lies, the admin script token and the service client's id and secret are left out of every child's environment by exact name (`process.InheritedEnv`), also when `terminal.allowed_env_vars` names one. Every other name on that list is passed as before.
- **1.17 (2026-12-24)** — **macOS has the file jail too (proposed; in force when the owner merges the pull request that carries this text; ADR-0186).** Every child there now runs under Seatbelt, which is part of macOS, with no install and no setting: files, IP, Unix sockets and signals. `Effective` gains `environments`: whether a child is refused reading what other programs were started with, keys included; macOS measures it at start-up. The Linux jail also reads `/etc/mime.types`, `/usr/include` and `/usr/local/go`, so building code and serving a page need no granted folder. Item 8 in II.7.
- **1.16 (2026-12-24)** — **A child cannot signal a process outside its own jail (proposed; in force when the owner merges the pull request that carries this text).** Measured on kernel 7.0: a jailed child could signal any process of the service's user, so it could stop the service or a model server. Every child is now under Landlock's signal scope where the kernel has it (ABI 6, kernel 6.12 or later). It has no switch of its own: it is part of the file jail, so turning that off turns it off, and `Effective` says so. `Effective` gains `signals`, which names the gap on an older kernel. Closing a shell now also stops the background programs it started; before, they kept running with nobody able to stop them. Item 7 in II.7.
- **1.15 (2026-12-18)** — **A child with its network off is refused every IP socket, not only TCP (proposed; in force when the owner merges the pull request that carries this text).** Found by the D0 eval of scripted sources: with `NoNetwork` on and Landlock ABI 4, a TCP connect, a read outside the root and a write outside it were refused, but a UDP `sendto` succeeded, because Landlock's network rule covers TCP bind and connect only. The runner's seccomp filter (item 6) now also refuses `socket(AF_INET)` and `socket(AF_INET6)` (EACCES, any type: TCP, UDP, raw) when the spawn's network is off (`LLMPROXY_SANDBOX_INET_DENY`), on any kernel and whatever the Unix-socket switches say, and refuses `io_uring_setup` whenever any denial is on. A runner asked for it that cannot install it fails before the command runs, with no operator switch to lift it. Netlink, `AF_PACKET` and `socketpair` are not named. `Effective().network` now reports `seccomp` where the filter can be installed. The OS still cannot tell the LAN from the internet: network off is all or nothing (item 5, pitfall 96).
- **1.14 (2026-12-10)** — A blocked tool call can also be answered from the owner's phone (SPEC-009 1.16). Answering is one function,
  `assistant.ResolveGuardrailDecision`, used by the web handler and by a connector's button, so the late "allow and remember" rule
  (an expired wait takes only that answer, persists the override, and leaves the current call skipped) is the same on both.
  The web decision route needs a signed-in session but **not** a step-up (it is not in `stepUpExact`), so the phone's "Always allow" does not skip
  a step the web UI asks for; the phone is authenticated by the connector's webhook secret and the owner check (ADR-0132).

- **1.13 (2026-12-03, v0.162.0)** — **The terminal does not name the owner's saved services (ADR-0104).** After the terminal's own rules, a command that names the host of a saved HTTP source or MCP server as a whole host (case-insensitive; the characters around it are not letters, digits, `.`, `-` or `_`) is refused with `ErrServiceHost`, naming the service and pointing at its tool. The hosts come from the stack's services (`stacksdk.Service.Host`, cleaned by the core) at every call (`GuardrailEngine.SetServiceHosts`, wired in `toolregistry.InitializeAgentStack`). `localhost`, `*.localhost` and loopback addresses are not guarded. An approval of that exact call lets it through. A host spelled another way is not caught. Tests: `guardrails/servicehosts_test.go`, `toolregistry/dynamic_test.go`, `stacks/agents/services_test.go`.
- **1.12 (2026-11-30)** — **Widening the scan scope asks for the passphrase, and a refused scan can offer the grant in the chat (Feature Builder G2, plan `assistant-ui/feature-builder-assistant-screen.md`).** (1) `PUT /admin/api/netaudit/scope` asks for the passphrase only when it **widens**: an entry that resolves to a block no declared range covers (decided on the resolved blocks, so a name or a range counts; `Scope.Plan`), or `allow_unconfined` turned on. It is decided before anything is saved, and what is saved is the plan that was judged (`Scope.SetResolved`), so a name that resolves differently a second time cannot widen unasked. Narrowing, an unchanged list and the per-device time limit need no passphrase. A script token can never widen the scope (`RefuseStepUp`). (2) `POST /admin/api/netaudit/scope/preview` says what adding one entry would do (`added` with the address count, `widens`, or `refused` with why); it reads and stores nothing. (3) A scan the owner's ranges refuse returns a typed `models.SetupNeeded` (the block parsed from the request, never the model's words); the agent emits a `setup_needed` event only in an attended web chat (not an unattended run, not a connector chat); the chat's card is the only way in, and its button goes through (1). (4) **No tool call widens anything** is a test: `app/no_tool_widens_test.go` fails if any Go source of the backend or the stacks other than the scope handler and `scope.go` calls the scope setters or writes `ScanRanges` / `AllowUnconfined`. Tests: `scope_plan_test.go`, `netaudit_scope_stepup_test.go`, `netaudit_scope_preview_test.go`, `scantool_test.go`, `setup_needed_test.go`.
- **1.11 (2026-11-09)** — **A spawn with no workspace is confined too (v0.63.0, helper design D9).** `Provider.Wrap` used to return at once when `WorkspaceView.RootPath` was empty, so a one-shot that belongs to no workspace (`TerminalTools.executeLocal` with no workspace id) ran with no file jail and no Unix-socket filter, although the filter is what keeps every child from the privileged helper's socket. The Linux provider now wraps it as it wraps any other: `DefaultProfile("")` grants the read-only toolchain, loader and support paths and nothing writable (only `/dev/null`), so the child can run but can neither write a file nor read the operator's home. The Unix-socket denial, the TCP denial where the kernel can express it and the file-size cap apply as before. Checked on Linux (colima, Landlock): `TestLandlockRootlessProbe` runs a dynamically linked shell under that profile, which starts and cannot create a file; `TestLandlockWrapFiltersASpawnWithNoWorkspace`. macOS has no provider and is unchanged. Production reaches this path only when a terminal command is run with no workspace id (the assistant, automations and `/run` always carry one), so the change closes a gap more than it alters a flow.
- **1.10 (2026-11-06)** — **The Unix-socket filter is installed through `prctl`, not the `seccomp(2)` syscall (v0.55.1).** The service's systemd unit allows `@system-service` and three Landlock calls, and systemd keeps `seccomp(2)` in `@sandbox`, which the unit does not list, so under the real unit the filter's installation answered "operation not permitted" and every guarded program failed closed (vertex, 2026-11-06: the nightly audit died with `nmap failed: ... seccomp: install the unix socket filter: operation not permitted`). `prctl(PR_SET_SECCOMP)` is allowed by the unit. The filter now covers the calling thread only, which the runner pins and execs from; a failure message names `sandboxing.unix_sockets: true` as the way to run without it.
- **1.9 (2026-11-06)** — **Children are refused Unix sockets (v0.55.0).** The Landlock jail controls files, not the connection to a path-based Unix socket (measured on kernel 6.8, ABI 4: a read outside the grant was denied, a connection to a socket outside it allowed), so a jailed child could reach the system D-Bus or any control socket its user may open. The runner now installs a seccomp filter that refuses `socket(AF_UNIX)` (EACCES) and `io_uring_setup` (EPERM, which can open sockets without the socket call), on linux/amd64 and linux/arm64; `socketpair` and TCP are untouched. It applies to every child (agent shells, one-shots, guarded programs) unless the spawn site allows Unix sockets for itself (`WorkspaceView.AllowUnixSockets`, `progexec.Invocation.AllowUnixSockets`) or the operator turns on **Let programs use Unix sockets** on the Security page (`sandboxing.unix_sockets: true`, read at start-up; the page keeps the value through every save, which replaces the whole block). `Effective` gains `unix_sockets` (seccomp, or none with the reason). A runner asked for the filter that cannot apply it fails closed; a provider on an architecture without the filter does not request it and says so. `progexec.Invocation.NoNetwork` gives a program that has no use for TCP the Landlock TCP denial. The one program allowed Unix sockets is `nmcli` (the Wi-Fi look, `core/netaudit/wifilook`), with no network and fixed arguments (Constitution II.3, proposed; ADR-0031). Possible breakage for agents: programs that make a Unix socket themselves (tmux, an ssh ControlMaster, syslog, a D-Bus or docker client, Playwright or Chromium, Python 3.14's default multiprocessing, `.local` lookups through avahi) now get "permission denied".
- **1.8 (2026-11-05)** — **Lock down** (plan `security-self-protection-and-agent-watch` P6): while the operator's lock down switch is on
  (`core/lockdown`, `lockdown.json` in the data root, step-up `POST`/`DELETE /admin/api/lockdown`), the hard gate refuses the terminal,
  every host-network-gated tool and every tool outside the built-in catalog (MCP tools) with `lockdown.ErrLockedDown` before any override or approval, and the agent loop treats it as a security
  boundary (no approval prompt). Reading and writing the workspace stays allowed. A switch file that cannot be read keeps lock down on.
  Guardrail refusals and approval prompts are also recorded, by name only, in the agent security record (kept by the Agents stack, `stacks/agents`, fed by `core/agentwatch`).
- **1.7 (2026-10-25)** — Guarded programs (new §II.7.6): a known external program (nmap first) is started only by
  `platform/progexec` with code-built arguments, an explicit environment and a private run directory, through the
  sandbox provider; on a host with no OS file confinement it does not run unless the operator opts in. The scan tool
  moves to its own category: `scan_local_network` is replaced by `network_scan` (category `netaudit`). Tool facts
  (category, effect, network reach, gate) now come from one catalog (`models/tool_catalog.go`), from which
  `hostNetworkGatedTools` and `scopeForbiddenTools` are derived. Constitution text for guarded programs is drafted in
  `docs/PLANS/ARCHIVE/cross-cutting/network-audit.md` §8 and awaits the security review.
- **1.6 (2026-10-22)** — An approval covers the call the user was shown, not the tool. "Allow once" (and an "Allow and
  remember" with nothing to remember) used to mark the whole tool for 30 minutes: every other command, path or query in
  that workspace then skipped the guardrails, the secret check included. `MarkApproved` now records the tool with the
  exact arguments (a SHA-256 of them, compared byte for byte), so a different call is asked about again. The tool-level
  mark remains only as the schema-visibility signal for a policy-disabled tool (`DisabledToolNames`), where it grants
  no call. Allow and remember still saves the rule to the workspace config as before.
- **1.5 (2026-10-20)** — `read_file` can read a long file in pieces: optional `offset` and `limit` (bytes, numbers or numeric text),
  each piece ending with the offset to continue from and sized so that, JSON-encoded, it fits the result cap and is not cut
  again. Without them a long file is still returned as its start and end, and the message now names the real way to read the
  rest. Path validation, extension, jail and read-only rules apply to every piece exactly as to a whole read.
- **1.4 (2026-10-17)** — The workspace's `AGENTS.md` is read-only to the agent (§II.8). `write_file`, `append_file` and
  `edit_file_block` refuse it by name, in any case and at any depth, and through a link that resolves to it
  (`tools.ErrInstructionFileReadOnly`); reading stays allowed. The agent loop treats the refusal as a security boundary:
  it is never offered for approval and no override lifts it. `edit_file_block` is now validated like the other file
  writes: the guardrail engine used to skip it, and the tool checked its path as a read, so the filesystem's read-only
  mode and the extension list never applied to it. The shell is not covered (§II.8).
- **1.1 (2026-09-06)** — OS Enforcement Layer + network default-off (new §II.7). Host
  sandboxing switches (`sandboxing.filesystem`, `sandboxing.network`) are hard gates OUTSIDE
  the override stack (§II.2): `MergeWith` may tighten, never re-enable a switch the host
  turned off. Network-off hides network-category tools at the schema narrow waist (§II.6) in
  both native and XML-text modes and denies residual calls synchronously (never the approval
  flow). Downgrade-never-bypass + `Effective` read-time reporting added (host-settings GET,
  never persisted; see §II.7.4). Frontmatter
  `constitution_references` corrected `[I.5]`→`[II.3]` (Constitution §I has four items; the
  sandbox law is Constitution II.3). Mechanism and phases: plan
  `docs/PLANS/ARCHIVE/cross-cutting/agent-os-sandboxing.md` (rev 2).

## I. Intent

The guardrail engine validates every tool call against configurable rules before execution.
It prevents the agent from executing dangerous commands, accessing restricted paths, or
leaking secrets. Blocked calls pause for user approval via a decision flow.

## II. Functional Requirements

### 1. Validation Hierarchy

Tool calls are validated in order:

1. **Global** — Secret pattern detection (API keys), user-defined blocked patterns (regex).
2. **Terminal** — Command whitelist, blocked patterns, blocked filenames (inherited from the
   filesystem `blocked_filenames` list **plus** the internal invariant paths, merged via
   `effectiveBlockedFilenames`), path jail prevention, timeout enforcement, external path
   access (workspace-level only), and no command that names a saved service's host (ADR-0104). The whitelist is enforced on **every command the shell would run**: the command is
   parsed as bash (`mvdan.cc/sh/v3/syntax`, `internal/core/tools/shell_commands.go`) and the
   tree is walked, so commands in pipelines and lists, loop and branch bodies, subshells and
   groups, function bodies, `&` jobs, command substitutions (`$(...)`, backticks), process
   substitutions and unquoted heredoc bodies are all checked, and shell syntax (`for`, `do`,
   `done`, `if`/`then`/`fi`, assignments, comments) is never mistaken for a command. A command
   the shell would reject (an unterminated quote or heredoc, a stray `fi`) is rejected fail-closed;
   one whose **name is not a literal** (`$CMD`, `$(echo rm)`), or that a wrapper or shell
   launcher makes unreadable (below), is rejected fail-closed **when an allowed list is set**
   (without one there are no names to check, so it runs as before); `executeShell` re-parses
   before touching the persistent shell so a malformed command can never wedge the shared
   session. A shell launcher's `-c` argument (`bash -c`, `sh -lc`) is validated recursively and
   must itself be a literal; a launcher with no `-c` and no script file (it would read stdin, as
   in `echo rm | bash`) and `eval` of a non-literal are refused. **Wrappers** that launch another
   program by argument (`env`, `nohup`, `nice`, `timeout`, `command`, `builtin`, `exec`, `sudo`,
   `xargs`, `find -exec/-execdir/-ok/-okdir`) are unwrapped to any depth
   (`internal/core/tools/shell_wrappers.go`), so `env rm x` needs `rm` allowed; an option the
   table does not know, a non-literal option or launched name, and `env -S` are refused. The
   interpreters themselves (`python -c`, `node -e`, `npx`, `npm run`, `git -c alias`, `go run`)
   stay as open as the allowed list makes them: narrowing it is a policy choice.
   "Allow and remember" is planned once: the blocked-step event (`guardrail_blocked`) carries
   `remember` (one line per change, e.g. "Allow the command: wc") and `remember_reason` (why
   there is nothing to remember), and the save applies the same plan. It saves only commands
   (`tools.ShellCommandNames`) that are not allowed yet, never syntax words, and nothing when
   the command cannot be read; the prompt disables "Allow and remember" when the plan is empty.
   In addition to the input-side
   denial, terminal **output** is scrubbed of blocked-path references
   (`redactBlockedPaths`): recursive commands (`find .`, `du -sh .`, `ls -la`, `tree`)
   emit blocked paths even when no explicit operand was written, so the same invariant is
   enforced on output before the result reaches the agent.
3. **Filesystem** — Path validation, extension whitelist, filename blocking (user
   `blocked_filenames` merged with internal invariant paths), read-only enforcement, path
   jail. Directory listings hide the same merged blocked set — an internal path (`.sandbox`)
   must not even appear as an entry. `read_file` takes optional `offset`/`limit` (bytes) to read a long file in pieces; the
   same validation applies to each piece.

Internal invariant paths (currently `.sandbox`, the sandbox runtime directory) are defined
once in `tools/security.go` (`internalBlockedPaths`) and enforced uniformly across every
surface — filesystem validation, directory listings, terminal input, terminal output — via
the shared `blockedFilename` / `blockedPathEntry` helpers. Adding a new internal path is a
one-line list entry; no per-tool code.
4. **Network** — LAN/Internet boundary, domain blocking, IP blocking.
5. **Search** — Query length limits, site blocking.
6. **Communication** — Review requirement, message limits.

### 2. Override Stack (highest priority last)

1. Provider Manifests (embedded defaults from `manifests/*.json`).
2. `settings.yml` → `guardrails:` (user-level overrides).
3. `{workspace}/config.yaml` → `guardrails:` (workspace-level overrides).

Merging is via `AgentGuardrailsConfig.MergeWith()`: most categories OR booleans, override
non-zero ints, and merge slices with dedup. The **network block** is presence-aware instead —
if a layer's decoded document contains a `network:` block, its `enabled` / `allowlanaccess` /
`allowinternetaccess` values replace the inherited ones (so a workspace can **restrict** with an
explicit `false`, not only loosen), while a layer that omits the block inherits the baseline.
Presence is recorded at YAML decode time (`NetworkGuardrailsConfig.UnmarshalYAML`) and is never
persisted; L0 (`sandboxing.network`) remains the hard ceiling regardless.

### 3. Guardrail Decision (Approval) Flow

When a tool call is blocked:

1. `ValidateToolCall()` fails → creates `GuardrailBlockedPayload` with `decision_id`.
2. `onGuardrail` callback registers a channel in `GuardrailDecisionStore` + publishes SSE event. The event is stamped with the **producer's channel** (`ChannelAssistant` for chat, `ChannelAutomation` for runs): the event bus partitions by channel and defaults empty to `automation`, so an assistant approval without a channel never reaches the assistant SSE and the chat shows no banner while the backend waits the full timeout.
3. Agent blocks on channel for up to `GuardrailApprovalTimeout` (default 5 min, per-model configurable via `guardrail_approval_timeout_seconds`) waiting for user decision.
4. User approves/denies via `POST /admin/api/conversation/guardrail-decision` (the `GuardrailBanner` component posts directly; the assistant chat wires `@allow/@deny` to `submitDecision`, mirroring the automation console).
5. If approved with `persist: true` → `PersistOverride()` writes to workspace `config.yaml`. Either way the approved call (tool + exact arguments) passes for 30 minutes in that workspace (`MarkApproved`); no other call does.
6. Agent continues or fails based on decision.

**Automation runs never wait for approval** (Constitution II.10): the
`automation` channel has no interactive user, so non-security guardrail
violations are denied immediately — the tool result is fed back to the model
with hard policy guidance ("Action blocked by security policy. Do NOT retry,
rephrase, or attempt the same outcome via a different path") and the run
continues. Waiting for an approval prompt in an unattended run previously
burned the full `GuardrailApprovalTimeout` and aborted the run with a
misleading `context deadline exceeded` when the run's own deadline expired.
Security-boundary violations are always synchronous rejections regardless of
channel.

Synchronous rejections (no approval flow — e.g. path/workspace boundary checks that
never prompt) publish a `guardrail_violation` lifecycle event with payload `{tool, error}`.
The frontend surfaces it as its own chat segment so the block is visible without a preceding
`tool_call`/`tool_result` pair.

**Tool-terminal errors are a separate axis.** A tool that fails for an operator-actionable
reason (missing/rejected credential) is classified by the **agent loop**, not this engine:
the tool is disabled for the run and, in automation, the run fails — this is about the tool
*not working*, not about *permission*. Guardrail denials remain about permission and route
through the flow above. See SPEC-001 §II.6 and
`docs/PLANS/ARCHIVE/cross-cutting/tool-error-classification.md`.

### 4. Tool-Level Guardrail Configuration

Each tool manifest (`manifests/*.json`) defines default guardrails:

```json
{
  "guardrails": {
    "enabled": true,
    "require_review": false,
    "max_messages_per_task": 5
  }
}
```

- `enabled`: Whether guardrail validation runs for this tool.
- `require_review`: Whether all calls to this tool require human approval.
- Communication tools default to `require_review: true` with a per-task message cap.

### 5. External Path Access (Terminal)

**Granted folders (ADR-0094).** A workspace's folders beyond its own are one list, `granted_folders` (`[{path, mode}]`, `mode` `read` or `write`), at the top of the workspace
config and **not** in its guardrail layer (a layer is merged over the global policy with its zero values, so a grant must never create one). The file tools and the terminal both read it; neither has a list of its own.
The file tools may read a `read` folder and change a `write` folder (and the workspace); the terminal's parser may name `write`
folders only, because it cannot tell a read from a change. `TerminalGuardrailsConfig.AllowedExternalPaths`,
`FileSystemGuardrailsConfig.AllowedPaths` and `ReadOnlyPaths` still exist but are **derived** on every read
(`AgentGuardrailsConfig.WithRoots`) and never stored. The roots pass through `tools.IsSecurePath`, which skips a root that is the system
root, the home folder, a parent of it, or holds or lies under the service's settings, secrets, keys, database, profiles or metadata, and
refuses a path in those places inside any root (`GrantRules`, built by `app/grantrules.go`). Only the owner widens the list: `PUT
/admin/api/grants` is a step-up route, `POST /admin/api/grants/narrow` accepts only a narrower list, and the generic workspace-config and
settings writes keep the stored grants whatever they are sent. "Allow and remember" remembers a file type and never a folder. On Linux the
grants are also Landlock rules for the shells (`read` read-only, `write` read-write); on macOS they are Seatbelt rules with the same meaning. On a host with no jail the list is a rule on literal
paths and a path built at run time is not stopped.

A small **implicit always-safe set** is exempt from the absolute-path jail without any
configuration: currently `/dev/null` (the universal output sink — writes are discarded, reads
return EOF). It is matched by exact literal only, so permitting it does not open up `/dev/*`
(`/dev/random`, `/dev/urandom`, block devices, etc. remain blocked). This keeps the standard
`... > /dev/null` / `2>/dev/null` idiom working without requiring an `allowedexternalpaths` entry.

### 6. Schema/Policy Consistency (Static Tool Availability)

`DisabledToolNames(workspaceID)` returns the tool names whose category has a hard "disabled by
policy" gate (`Enabled == false`), or whose category is closed by the host-level network gate
(§II.7): `notify_user` (Communication), `internet_search` (Search),
`fetch_url` / `get_network_info` (Network) and `network_scan` (Netaudit). Workspace overrides are merged
exactly as `ValidateToolCall` resolves them, and tools with an active in-memory override are
skipped. Terminal/filesystem categories are allowlist-based (no `Enabled` hard gate) and are not
covered.

The agent tool schema is derived from this set at one narrow waist (`resolveToolProvider` in
`NewAgent`), so no strategy or channel can ever observe a tool the policy statically disables.
`RequireReview`, allowlists, and blocked-domain checks remain execution-time gates — they never
hide a tool from the schema.

`internet_search` is additionally hidden while no search provider is usable. The engine holds a
live availability predicate (`SetSearchAvailable`, mirroring `SetHostNetworkAllowed`) that reports
whether the selected provider is registered and its `search:<provider>` secret is non-empty. It is
read with no I/O from the live registry config + secrets store, so an operator change applies to
the next run without a restart. A nil predicate leaves the previous behaviour (availability
governed only by the `Search.Enabled` tier). Schema-hide is the only gate: a residual call reaches
the tool and returns its own `ErrSearchNotConfigured`, recorded as a non-approvable tool result —
never an approval prompt.

### 7. OS Enforcement Layer (host sandboxing — under guardrails, never a replacement)

Host-level OS sandboxing (plan: `docs/PLANS/ARCHIVE/cross-cutting/agent-os-sandboxing.md`) sits
*underneath* this engine as a behavioral backstop for agent-spawned child processes. Contract:

1. **One pipeline, two enforcement kinds.** Guardrail stages reason over tool-call *intent*
   (schema presence, per-call validation, approval). The OS layer reasons over child-process
   *behavior* (filesystem/network syscalls) at spawn time. Neither replaces the other:
   in-process tools cannot be OS-sandboxed; shell children cannot be Go-gated. Guardrail
   denial of intent and kernel denial of behavior compose as defense in depth.
2. **Host switches are hard gates outside the override stack.** `sandboxing.filesystem` and
   `sandboxing.network` are host-level ceilings. The override stack (§II.2) may loosen within
   the guardrail tier — workspace overrides and persisted approvals must NEVER re-enable a
   switch the host turned off. Effective scope is resolved per run as a function of host
   state + merged guardrails + the run's network grant (assistant: workspace scope;
   automation: declared grant or workspace scope).
3. **Network default-off.** When the effective network scope is none, network-category tools
   (`fetch_url`, `network_scan`, `get_network_info`, `internet_search`, connector-send)
   are hidden at the schema narrow waist (§II.6) in BOTH native and XML-text tool modes, and
   any residual call path returns a synchronous, non-approvable security-boundary rejection —
   never the approval flow (§II.3). Inbound webhook receipt is exempt (server-side,
   Constitution I.4); outbound connector sends are gated.

   The two host/workspace network abilities (LAN, Internet) are **independent** — Internet
   does not imply LAN. The resolved run scope is the full combination: `none` (off), `lan`
   (local network only), `internet_only` (internet with the local network blocked), or
   `internet` (both). At `lan`, internet-only egress (`internet_search`, connector send) is
   hidden and hard-denied; at `internet_only`, the local-network tools (`network_scan`,
   `get_network_info`, and `fetch_url` to private addresses) are hidden and hard-denied. The
   forbidden sets come from one source (`scopeForbiddenTools`), shared by the schema
   (`DisabledToolNamesForScope`) and the non-approvable hard gate (`securityHardGates`).
4. **Downgrade-never-bypass + Effective state.** If requested OS enforcement is unavailable on
   the host (kernel/ABI limits, deprecated or absent mechanism), the strongest available
   subset is enforced and `Effective` — a read-time projection surfaced next to `Functional`
   in host settings, never persisted into `settings.yml` — reports requested-vs-actual per
   surface (filesystem, OS network, Unix sockets, signals, other programs' environments and where a shell may connect, each a mechanism + reason, and the provider). Memory
   is deployment-level (Linux systemd unit cgroup `MemoryMax`/`MemoryHigh`; macOS cannot cap
   per-process memory — measured) and is NOT part of the per-process Effective projection.
   Silent absence of enforcement is a bug.
5. **Shell network state is a process-level OS property (D8).** When the effective run scope
   is none, shells are pooled under `networkOn=false` and the OS layer denies new TCP
   binds/connects where the kernel can (Landlock ABI v4+, kernel ≥ 6.7; this denies ALL
   binds/connects for network-off children, including loopback binds) and refuses every IP
   socket, UDP included, with the seccomp filter of item 6 wherever that can be installed
   (linux/amd64 and linux/arm64, any kernel); where neither can, `Effective` reports the gap and
   enforcement relies on the Go tool layer and the optional egress proxy. A `networkOn=true` shell reaches both LAN and the internet (the OS cannot
   split them) — LAN-vs-internet, including `internet_only`'s LAN ban, is enforced only on the
   in-process tools; closing the shell path requires `sandboxing.egress_only` (item 9).
   The egress proxy additionally refuses, at dial time and regardless of host policy, any resolved
   destination that is unspecified (`0.0.0.0`/`::`), loopback, link-local or multicast (403) — the same
   classifier (`platform/network.CheckAlwaysBlocked`) the in-process tools use; CGNAT (`100.64.0.0/10`,
   e.g. Tailscale) counts as LAN, not internet. This covers traffic that rides the proxy only: shells
   still bypass it unless they are held to it, and always for `127.0.0.1`/`localhost`/`::1` via `NO_PROXY` (item 9).
   With the proxy on, the in-process `fetch_url` applies the LAN/internet policy to the original URL and to
   every redirect target before following it; the proxy re-resolves names without that policy, so a DNS answer
   that changes to a LAN address between the two lookups is a known residual.
6. **Children are refused Unix sockets (1.9).** Landlock (ABI up to 8) does not control the connection to a path-based Unix socket, so the runner adds a seccomp filter to every child (`platform/sandbox/seccomp_linux.go`): `socket(AF_UNIX)` returns EACCES, `io_uring_setup` EPERM, a call through another architecture or the x32 ABI kills the process, and everything else is allowed. `socketpair` is not refused (an anonymous pair cannot reach a path; node and python use them). The denial is the default; a spawn site that talks to a local daemon allows Unix sockets for itself in code (`nmcli`, over D-Bus), and the operator can lift it for all children with `sandboxing.unix_sockets: true`. Where the filter cannot be applied (any architecture but amd64 and arm64) the provider does not request it and `Effective().unix_sockets` says `none` with the reason; where it is requested and the runner cannot install it, the spawn fails and the command never runs.
   **The same filter refuses IP sockets for a network-off child (1.15).** `socket(AF_INET)` and `socket(AF_INET6)` return EACCES for every socket type when the spawn's network is off (marker `LLMPROXY_SANDBOX_INET_DENY`, set from `WorkspaceView.NetworkOn` alone: not the Landlock ABI, not the Unix-socket switches), and `io_uring_setup` is refused whenever either denial is on, because io_uring can open a socket without the socket call. Netlink (interface and route state), `AF_PACKET` (the privileged helper's capture, which needs a capability) and `socketpair` are not refused. There is no operator switch for it: a spawn that is meant to have no network must not run with one, and a runner that cannot install the filter fails closed. Not covered: file descriptors passed in from outside; macOS is item 8. A side effect: an address lookup in a network-off child sees no IPv6 (`getent hosts localhost` answers `127.0.0.1`, not `::1`).

7. **Children cannot signal outside their jail (1.16).** On Landlock ABI 6 or later (kernel 6.12) every child's ruleset carries `LANDLOCK_SCOPE_SIGNAL` (`platform/sandbox/landlock_linux.go`, `handledScopes`): a signal to a process outside the child's own domain returns EPERM, and one to a process it started itself works. The service is outside, so it still stops a child on a timeout or cancel. Each spawn is its own domain, so a command in one shell cannot stop a program started from another shell or a one-shot. On an older kernel the ruleset is made without the scope, the child still runs, and `Effective().signals` says `none` with the reason; the same when the file jail is switched off. Not covered: seeing other processes (`/proc`, pitfall 97). macOS: item 8.
   Because the next shell can no longer stop them, **closing a shell stops what it started**: on a reset, a policy or grant change, the idle limit and shutdown the service sends SIGTERM to the shell's process group, then SIGKILL after 2 seconds (`shell.ShellSession.Cleanup`, `process.StopGroup`). A program that made its own session (`setsid`) is not reached.

8. **macOS: one Seatbelt profile for every surface (1.17, ADR-0186).** The runner caps the file size and then becomes `/usr/bin/sandbox-exec` with the child's profile (`platform/sandbox/seatbelt.go` writes it, `seatbelt_darwin.go` applies it). The profile starts from `(deny default)`. A child reads and changes its workspace and the write grants; reads the read grants, the system's programs and libraries, the developer tools in use and the program folders of Homebrew and `/usr/local` (not their `etc` and `var`); uses IP only with its network on, and then reaches the name resolver's socket; connects to no other Unix socket unless allowed; signals only processes of its own jail; and reaches no service of another app. A path travels as a parameter, never in the profile's text. That a file exists is visible, as on Linux; its content is not.
   At start-up the service runs `/usr/bin/true` under a real profile, once: if that fails, `Effective` says `none` with the reason. It also tries, from inside a jail, to read how the service itself was started, and `Effective().environments` reports the answer, because the rules that refuse it (`process-info` and `sysctl kern.proc`, both needed) are not documented by Apple. A probe that does not run counts as "can read". Others measured that the rules do not hold between programs of one process group; every child gets a group of its own (`process.AgentCommand`). Not covered: memory (macOS sets no cap), so scripted sources (ADR-0152) stay unavailable there; setuid programs such as `ps` do not start in the jail.

9. **Where a shell may connect (1.19, ADR-0187).** A spawn marked `WorkspaceView.AgentShell` with its network on carries `Config.ShellPorts` (`platform/sandbox/ports.go`). By default it may connect to every TCP port but the service's own, on any computer. With `sandboxing.egress_only: true` and an egress proxy port it may connect to that port alone, UDP and raw IP sockets are refused, and this holds also when the proxy did not start. It may start a server in both cases. On Linux this is Landlock's connect rule (ABI 4) with a seccomp filter that leaves TCP as the only IP stream socket (MPTCP answers EPROTONOSUPPORT, SMC EACCES, a send that opens a connection EOPNOTSUPP); both are needed, or `Effective().shell_ports` says `none`. The rule names a port and not an address, which the reason states. On macOS it is part of the Seatbelt profile, and proxy-only names this computer. Guarded programs carry no such limit. In the service process, `network.OwnPort` refuses the port on the computer's own addresses for the agent's network tools (first check, redirect and dial) and in the egress proxy; the owner's saved sources and the network audit are not limited. Not covered: the service's public name through a tunnel.

6. **Guarded programs (`platform/progexec`).** A tool that runs a known external program does not use the
   shell. The runner: refuses an invocation without an explicit environment (a nil one would inherit the host's), a
   run directory, a timeout and an output cap; resolves the binary itself and builds the command through
   `process.AgentCommand` (own process group, killed whole on timeout or cancel); wraps it with the sandbox
   provider, confined to a private per-run directory plus read-only grants for the program's own data
   (`WorkspaceView.ReadPaths`); and returns stdout only, capped. It fails closed on what the provider actually
   enforces: when `Effective().Filesystem.Mechanism` is `none` (`sandboxing.filesystem` off, or a host with no jail) the
   program does not start unless the operator has set `netaudit.allow_unconfined` — a development shortcut. The set of
   files that may call `process.AgentCommand` is pinned by a test, so a new spawn site is a reviewed change.
   Targets are policy in the domain, not the runner: `platform/scanscope` authorises every scan target (resolved in
   process, every address private IPv4 and inside the operator's declared ranges; empty list = scanning off) and the
   engines receive addresses only. A scan uses an unprivileged connect scan, never a model-chosen flag; a
   `local_only` profile (SPEC-012) refuses to run on a non-local model client.

Security-boundary denials from either kind surface as guardrail *rejections* on the existing
synchronous path (§II.3): `guardrail_violation` event, tool not executed, `stopBatch` set —
with the model told not to retry, rephrase, or route around the block.

### 8. Instruction File Is Read-Only To The Agent

`AGENTS.md` holds the operator's instructions for a workspace and is read into every run, so an agent able to rewrite it
could plant instructions (for example from a page it read) that outlive the conversation. The file tools therefore refuse
every write to it (`validateFilePath` with `isWrite`, on the path as given and as resolved), for chats and automations
alike, whatever the guardrail settings; the user edits it in the Files view. **Not covered:** the terminal tool. A shell
can write a file in ways no command parser can list (a redirect, an interpreter, a script), so it is governed by its own
allow-list and approvals (§II.5), not by this rule. A load-time scan of the file's content (the layering plan's Phase 5)
is the second layer and is not built.

## III. Error Handling

- Guardrail violation returns a specific error message appended as a tool result.
- The agent receives: "Guardrail violation: [rule description]".
- The tool is NOT executed — result is synthetic.
- `stopBatch` is set to true to prevent further tool execution in the same turn.

## IV. Configuration

- `settings.yml` → `guardrails:` for user-level overrides.
- `{workspace}/config.yaml` → `guardrails:` for workspace-level overrides.
- Tool manifest `manifests/*.json` for embedded defaults.
- `GuardrailDecisionStore` in-memory for pending approval requests.
