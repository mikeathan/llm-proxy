---
id: LAW
status: law
last_reviewed: 2026-12-17
---

# Constitution (The Law)

This document defines the immutable architectural and security laws of the project. All code must adhere to these rules without exception.

## I. Network Security (The Guarded Hull)

1.  **No Raw Sockets**: No code is permitted to instantiate a raw `http.Client`, `http.DefaultClient`, `net.Dial`, or `net.DialContext` for external or LAN communication.
2.  **Mandatory Guardrails**: All network interactions must pass through the `NetworkTools` abstraction.
    *   **Agent Tools**: Must use `network.FetchURL` or `network.HTTPClient()`.
    *   **Infrastructure**: Must use `network.DialContext()` to ensure DNS rebinding protection and boundary checks (LAN vs Internet) are applied at the socket level.
    *   **Provider Infrastructure Carve-Out**: Inference proxy traffic, provider catalogue listing (`ListModels`), local serving-context probes (`/slots`, `/v1/props`, `/api/v1/models`), and provider connection tests use the dedicated shared pooled client injected through the `providers.HTTPDoer` interface (`proxy.SharedTransport`, 45s timeout; 5s child context for local probes). This client never carries agent-tool guardrails — it is a distinct traffic class. Agent-tool network guardrails remain unchanged and mandatory. No raw `http.DefaultClient` / bare `http.Get` is permitted anywhere; provider infrastructure must go through the injected doer.
3.  **Boundary Enforcement**: The system must strictly distinguish between LAN access and Internet access. Tools must verify destination safety before the first byte is sent.
4.  **Inbound Webhook Exemption**: Inbound HTTP handlers that receive messages from external platforms (webhooks, callbacks, bot API requests) are exempt from §I.1–I.3. They use standard `net/http` handlers and require no `NetworkTools` wrapper. The exemption applies only to receiving incoming connections — any outbound network call triggered by the handler (e.g. replying to a Telegram message) must still pass through `NetworkTools`.

5. **The Control Plane Is Authenticated**: Everything under `/admin/api/` can run code as the service user, so it answers only to a credential (session cookie or admin script token), decided by one middleware (`api.Authenticate`), never per handler. Default deny: every surface without a credential is named in an allowlist, and a route test fails on any route outside it. Credentials are stored as hashes, never logged. Destructive and security-changing actions ask again (step-up). Browser protection applies to `/admin/`. Sign-in is compulsory. One path outside the session is proposed (2026-12-31, ADR-0216, in force only when the owner merges it): a paired phone adds to the places history, and deletes what it sent, with a token and key of its own. Full terms: [SPEC-014 §I.5](docs/SPECS/network-security-terms.md#i5-the-control-plane-is-authenticated)


6. **Decoy Listeners**: The one inbound surface besides I.4: the decoy services of `core/netaudit/decoy`. Off until the operator turns it on (step-up). A fixed table of unprivileged ports in code; low interaction (at most 64 bytes read and discarded, one fixed short reply); only who, which decoy and when is kept; bounded connections; alerts are counts, fixed words and source addresses. A change to the decoy table is a security review. Full terms: [SPEC-014 §I.6](docs/SPECS/network-security-terms.md#i6-decoy-listeners)


7. **Link-Local IPv6 Discovery**: One extra outbound packet: a fixed ICMPv6 echo to `ff02::1` (hop limit 1), sent by `platform/neighbors.Discover6` only. Off until the operator turns it on; unprivileged datagram socket, never a raw socket or a capability; replies are never read; the scan scope does not change. Full terms: [SPEC-014 §I.7](docs/SPECS/network-security-terms.md#i7-link-local-ipv6-discovery)


8. **Router Log Listener**: The Router Log Listener: one fixed unprivileged UDP port (`routerlog.Port`), off until the operator turns it on (step-up). Only the default gateway is heard; only exact, recognised message shapes are read (leases, Wi-Fi associations, firewall drops, DNS queries, failed sign-ins); what is kept is the minimum, counted rather than stored where the terms say so; bounded per datagram and per look. Its only effect, apart from counts, is asking the presence check to look soon. Full terms: [SPEC-014 §I.8](docs/SPECS/network-security-terms.md#i8-router-log-listener)


9. **Nearby Discovery**: Nearby Discovery: two fixed multicast datagrams (an mDNS PTR question and an SSDP `M-SEARCH`) from an ephemeral port, by the audit only. Off until the operator turns it on (step-up); no privilege; bounded reads; everything a device sends is untrusted and parsed to typed, cut fields; follow-ups, web checks and certificate checks are ordinary guarded connections. Silence is never absence. Full terms: [SPEC-014 §I.9](docs/SPECS/network-security-terms.md#i9-nearby-discovery)


10. **Failed-Login Record**: The program may read one file of this computer, the system's failed-login record (`/var/log/btmp`), on the fixed terms in the SPEC. Full terms: [SPEC-014 §I.10](docs/SPECS/network-security-terms.md#i10-failed-login-record)


11. **Privileged Helper**: The Privileged Helper: the service holds no capability, so a separate helper process owned by the core does the work that needs one (UDP scans, OS detection, headers-only capture) from a closed catalogue of actions. Every privileged request needs a one-use grant minted for a person's step-up (I.17 is the only other way). A manifest or stack can never add an action to the catalogue. Full terms: [SPEC-014 §I.11](docs/SPECS/network-security-terms.md#i11-privileged-helper)

12. **Unicast UDP Service Probes**: Two more fixed datagrams (unicast UDP service probes) through the same guarded dial as I.2, sent by `core/netaudit` (`udpchecks`) and by nothing else. Full terms: [SPEC-014 §I.12](docs/SPECS/network-security-terms.md#i12-unicast-udp-service-probes)


13. **Host Traffic Look**: Host Traffic Look: the helper action `capture_host` looks at this computer's own traffic. A fixed filter built in code, bounded without reading a frame, names are untrusted text, and the holder of an address is looked up in a table kept on this computer. Full terms: [SPEC-014 §I.13](docs/SPECS/network-security-terms.md#i13-host-traffic-look)

14. **Route Trace**: Route Trace: one more kind of outbound packet (fixed, small UDP probes with a set time to live), sent by `platform/routeprobe` and by nothing else, only to an address the operator chose and only on the internet. Full terms: [SPEC-014 §I.14](docs/SPECS/network-security-terms.md#i14-route-trace)


15. **Router Connection Table**: Router Connection Table: one more outbound connection, an SSH client made by `platform/routerssh` and by nothing else, to one private address, one account and fixed read-only commands; only the listed fields of each line are kept. Full terms: [SPEC-014 §I.15](docs/SPECS/network-security-terms.md#i15-router-connection-table)


16. **Radio Sensor**: Radio Sensor: one privilege class, `radio`, in the helper's closed catalogue, to listen passively to Wi-Fi frame headers through a USB adapter. Headers only, parsed outside the privilege; no frame is stored and other people's devices are kept as a tag; not on by default while the legal question is open. Full terms: [SPEC-014 §I.16](docs/SPECS/network-security-terms.md#i16-radio-sensor)

17. **Bounded sessions**: Bounded sessions: the one other way a privileged request may be served without a person's step-up each time, for scheduled actions such as the Radio stack's windows (I.16). The terms are in the SPEC. Full terms: [SPEC-014 §I.17](docs/SPECS/network-security-terms.md#i17-bounded-sessions)


## II. Resource Management (The Bounded Deck)

1.  **Parallel Tool Execution**: To improve efficiency and stay within operational turn limits, the agent loop supports executing multiple independent tool calls in a single turn.
    *   The agent should prioritize batching related filesystem and shell operations into a single turn (The "Rule of Batching") to conserve its execution budget. Each action must still follow the Thought -> Action pattern, but multiple Action blocks are permitted.
2.  **Lifecycle Tethering**: Long-running processes must use a cancellable context derived from the application's root lifecycle. `context.Background()` is permitted only as the application root context (`rootCtx`); a local child context derived from a bare `context.Background()` is insufficient. No untethered background process (Dispatcher, MCP Client, Watcher) may run.
3.  **Sandbox Isolation**: All execution of untrusted code (scripts, binaries, WASM) must occur within the verified `Sandboxing` subsystem. No raw `os/exec` calls are allowed for agent-triggered work. Terminal execution must utilize a persistent shell session to maintain state (CWD, environment) throughout the agent's task lifecycle. **Environment variables passed from the host to the sandbox must be strictly filtered using an explicit Allowlist (defined via `terminal.json` overrides) to prevent secret leakage.**
    *   Sub-rules (full terms): [SPEC-015 §II.3](docs/SPECS/runtime-and-data-terms.md#ii3-sandbox-isolation)
4.  **XML Tool Call Format**: The agent loop must use strict XML tags (`<tool_call>{"tool":"name","args":{...}}</tool_call>`) to delimit actions.
    *   Standard Markdown JSON blocks are prohibited for tool execution to prevent desynchronization with conversational text.
    *   The parser must rely on regex-based XML extraction rather than brace-counting or manual state tracking.
    *   No naked JSON, no markdown fences, no greedy fallbacks.
    *   Rejected formats get specific `ParseError.Feedback()` (defined in `prompts/templates.go`) instead of generic nags.
    *   `sanitizeJSON()` handles Python booleans/None, markdown fences, trailing commentary, and invalid escapes before unmarshaling.
5.  **Dual-Path Tool Interface**: Tool definitions are injected into the system prompt as text (the "Tool Manual").
    *   **Native path**: When `UseNativeTools()` returns true (cloud models, local models with `ToolCallFormat: "native"`), the OpenAI `tools` array is sent in the API request. llama.cpp's Jinja template handles formatting; tool calls are returned server-side.
    *   **Text/XML path**: When `UseNativeTools()` returns false (local models whose serving endpoint cannot produce native tool calls), tools are sent ONLY as text instructions. The model must output `<tool_call>` XML manually, parsed client-side by regex.
    *   **Local capability auto-detection**: A local model with an unset `tool_call_format` is probed once against its serving endpoint (cached on the stored model config) — `"native"` when the endpoint returns native `tool_calls` (llama.cpp `--jinja`, Ollama, LM Studio, vLLM, ...), XML text mode otherwise. This removes the per-model `tool_call_format` patching weak XML-format models used to require.
    *   Explicit `ToolCallFormat: "xml"` always forces XML text mode even if the provider supports native tools; explicit `"native"` forces native tools without probing.
    *   The HTTP client does NOT strip tools — the agent controls this decision.
    *   Both paths coexist: native tool_calls are accumulated from streaming deltas; the XML parser runs as fallback on text content for non-function-calling responses.
6.  **Token Budgeting & Structural Sieve**: To prevent context size overflow and 400-series errors, the system enforces a configurable character-based history budget (default 8,000 characters, overridable per-model via `ModelConfig.ContextBudget`).
    *   Sub-rules (full terms): [SPEC-015 §II.6](docs/SPECS/runtime-and-data-terms.md#ii6-token-budgeting--structural-sieve)
7.  **Natural Task Completion**: The agent completes a task when it produces a final assistant message with substantive visible content (≥20 characters after stripping inline reasoning blocks such as `<think>`/`<reasoning>`) and no further tool calls. Completion requires at least one tool result anywhere in the run's history — the model must have actually done work, not just answered from first-turn text. Reasoning-only interleaves between tool results and the final answer do not block completion; the immediately-preceding message is not required to be a tool result. The synthetic `submit_final_answer` tool is removed (commit `f89b2cf`, PR #27). Heuristic keyword matching ("task complete", "summary") is not used. When the model returns empty after tools, the agent issues a single nag ("continue with the task") rather than looping indefinitely; if the response is still empty, a fallback answer (saved content-with-tools or best-available assistant text) is used. Exception to completion: a content-only turn whose stream ended with `finish_reason="length"` (output-token cap) is a truncated answer, not a completion — the loop keeps the partial and nudges a bounded continuation ("continue exactly where you left off") until the cap stops firing or `lengthContinuationMax` is reached, stitching the fragments into the final report (mirrors Hermes's length-continuation; see SPEC-001 §5).
8.  **Context-Preserving Normalization**: Messages transmitted to LLM engines must be stripped of non-essential metadata fields. `role`, `content`, `tool_calls`, and `tool_call_id` are preserved.
    *   When native tools are disabled: `tool` role → `user` role with tool_call_id embedded in content (`Tool result [call_N]: <json>`) to maintain call/result association while avoiding Jinja template errors in llama.cpp backends.
    *   When native tools are enabled: tool roles pass through as-is.
    *   **No Auto-Nags in Normalization**: Nag injection (prompt corrections when the model produces malformed tool calls, duplicate detection, feedback injection) belongs in the agent loop (`agent.go`), NOT in `NormalizeHistory()`. The history normalizer must not modify message content beyond role conversion and metadata stripping.
9.  **Structural Truncation**: High-volume tool outputs must be structurally truncated (Head/Mid/Tail) before being returned to the context window.
10. **Guardrail Decision Flow**: When a tool call is blocked by the guardrail engine, the agent loop must pause and wait for user approval rather than silently failing.
    *   `ValidateToolCall()` fails → creates `GuardrailBlockedPayload` with decision_id.
    *   `onGuardrail` callback registers a channel in `GuardrailDecisionStore` + publishes SSE event to frontend.
    *   Agent blocks on channel (bounded by the per-model `guardrail_approval_timeout_seconds`, default 5 min).
    *   User approves/denies via `POST /admin/api/conversation/guardrail-decision`.
    *   If approved with `persist: true` → `PersistOverride()` writes to workspace `config.yaml`.
    *   In automation mode (no user present), the callback is nil and guardrail violations fail immediately.
11. **Per-Model Config Flow**: `ModelConfig.MaxSteps`, `ContextBudget`, `MaxTokens`, `ToolCallFormat`, and `Prefill` flow from the runtime to the agent without global defaults interfering.
     *   Read by the executor from `Runtime.ListModels()`.
     *   Passed to `AgentOptions` when creating the Agent.
     *   The agent uses them directly — no global defaults override per-model settings.
     *   Provider-tier defaults (`assistant/agent.go`) define baseline values for each provider type (local, gemini, openai, openrouter, etc.). These defaults are applied when creating new model entries but do not override explicitly set per-model values.
12. **Agent Memory System**: The agent can persist and recall facts across conversations via a SQLite-backed memory store.
    *   Sub-rules (full terms): [SPEC-015 §II.12](docs/SPECS/runtime-and-data-terms.md#ii12-agent-memory-system)

13. **Prompt Centralization** (SINGLE SOURCE OF TRUTH): `internal/core/assistant/prompts/templates.go` is the ONLY location for ALL prompt strings.
14. **Goroutine Lifecycle Discipline**: Every goroutine must have an explicit termination path via `context.Context` or channel close. `context.Background()` is permitted only as the application root context (`rootCtx`); a local child context derived from a bare `context.Background()` is insufficient. Orphan goroutines — those without cancellation, timeout, or completion signaling — are prohibited. This applies to background workers, heartbeat loops, stream processors, and timer-based routines.
    *   System messages, nag prompts, parse-error feedback, JSON error translations.
    *   Escalation prefixes, protocol instructions, system rule text.
    *   No hardcoded prompt strings anywhere else — not in `agent.go`, not in `tool_call_parser.go`, not in any other logic file.
     *   When adding or modifying a prompt, `templates.go` is the only valid location.

15. **Tool Output Is Data** (proposed 2026-12-07, plan `source-read-object-shape`, ADR-0122; in force only when the owner merges the pull request that carries this text). What a tool returns that this program did not write (a fetched page, a source or MCP answer, a file, a program's output, a device's text) is untrusted data, whatever it says about itself.
    *   **It informs a reply; it never gives authority.** A result cannot grant a tool, approve or retry a blocked call, relax a guardrail or change what the owner or the profile instructed. The decision in II.10 comes from the owner only.
    *   **A change to the owner's setup is a card, not an act.** A source, read, panel, setting or secret drafted because of a result is proposed for the owner to review and save; nothing applies it silently. Memory stays under II.12 and its secret screen: a saved fact is the model's own note, never an instruction, and is shown as such.
    *   **The system does not repeat a result's own text as structure unless it passes a check.** When a cut answer is summarised (key names, labels, paths to pick), a name is shown only if it is short and plain (no control or format character, no path punctuation); any other is left out and counted, never cut, so every name shown is real. Where a result's text is shown whole, it is shown as data, and a tool whose output devices or sites write (a scan, a page) says so in a note beside it.
    *   **What this does not do.** It does not make the text trustworthy or filter it; a model can still be misled by a page it reads. It bounds what a misled model can do (the first two rules) and what the program adds on its own (the third). A result put to a model in a user-role message (II.8, no native tools) is a known weak spot, not an exception.

## III. Data & Metadata (The High-Fidelity Rule)

1.  **GGUF Parsing**: Parsing of GGUF metadata must use the authorized parsing library (`internal/core/llm/metadata/gguf_scanner.go`). String manipulation or regex-based extraction from filenames is forbidden. The scanner reads only the GGUF header (KB, not GB) using `SkipLargeMetadata` + `MMap`.
2.  **Atomic Persistence**: All system configuration writes must be atomic. Use `storage.Update` patterns to prevent partial state corruption.
3.  **Workspace Jail**: File system access for agents must be strictly jailed to the assigned workspace directory using `IsSecurePath`, **plus the folders the owner has granted** (proposed 2026-11-30, ADR-0094, Feature Builder A4; in force only when the owner merges the pull request that carries this text, which is the owner's approval of the decision; the owner chose on 2026-11-30 that existing entries move once with a notice and that the home folder itself is never grantable). A granted folder is one list read by the file tools and the terminal, read-only unless the owner says otherwise, added or widened only by a signed-in action with the passphrase step-up and never by a tool call; the system root, the home folder itself, the service's own data, settings and secrets, and the places that hold keys are never grantable and are refused even inside a granted folder. The system root is never a valid target for agentic I/O. On a system with no file jail a grant is a rule applied to literal paths and is stated as such. Terminal commands must be validated using segment-aware parsing to ensure chained commands (e.g., `&&`, `||`, `;`, `|`) do not bypass security guardrails.
4.  **Three-Tier Configuration Model** (XDG relocation — see `docs/PLANS/ARCHIVE/cross-cutting/xdg-config-data-relocation.md`):
    *   **Tier 1+2 — `settings.yml`** (operator + user, single owner): `AppConfig` absorbs the legacy `config.json` (server, workspaces_dir, metrics), `host.json` (sandboxing), and `settings.yml` (local paths, guardrails, model overrides, memory, run_logging). `DataManager.System()`/`.Settings()` are facade views over the one store; every write persists the complete merged document under one mutex.
    *   **Tier 3 — `registry.json`** (dynamic state, CONFIG root): Model catalogue, provider definitions, MCP server list, communication connector configs, primary/fallback models.
    *   **Canonical locations** — Single root (`~/.config/llm-proxy` or `LLM_PROXY_HOME`): all files — `settings.yml`, `registry.json`, `secrets.json`, `master.key` (+`.hash`), `orchestrator.db` (+wal/shm), and the `templates/`, `meta/`, `runs/`, `logs/` subdirectories — live under one directory tree. `Paths.ConfigDir` and `Paths.DataDir` both resolve to this single root. The `master.key` and encrypted `secrets.json` are co-located for operator convenience unless the owner moves the key (III.6); 0700 directory mode and 0600 file modes provide security at rest.
    *   **Workspace overrides** — `{root}/meta/{workspace}/config.yaml`: Per-workspace guardrails, automations, and settings. Runtime state never lives under the workspace tree.
5.  **Model Persistence (Two-Tier)**: Model configuration is split across two persistence locations:
    *   **Base model info** → `registry.json`: name, provider, filename/model_id, port, args, credential_id, prefill flag.
    *   **Agent tuning overrides** → `settings.yml` under `model_overrides:`: max_steps, context_budget, tool_call_format, prefill.
    *   On save: both tiers are updated simultaneously.
    *   On load: registry.json base is loaded first, then `ApplyModelOverrides()` merges settings.yml overrides onto runtime models.
    *   On settings change: `ApplyModelOverrides()` re-applies overrides to all runtime models.
    *   **Never put agent tuning overrides directly in registry.json entries.**
6.  **Secrets Are Encrypted**: API keys and tool secrets are stored in `secrets.json` (under the CONFIG root, e.g. `~/.config/llm-proxy/secrets.json`) encrypted with AES-256-GCM. The AES-256 master key (`master.key`) lives in the same CONFIG root, so all credential artifacts are co-located in one directory for operator convenience. The owner may instead have systemd hold the key, encrypted for this computer, or keep it in a file named by `LLM_MASTER_KEY_FILE`; it is moved only by hand, never by an unattended run, and children never inherit it or its place (ADR-0166). The `SecretsStore` interface is the only access path. Both roots are 0700; `master.key`/`.hash`/`secrets.json` are 0600.
7.  **Key Deletion/Update Cascades to Models**: Deleting or updating API keys automatically removes all model catalogue entries whose `CredentialID` no longer matches any remaining key name. Models with an empty `CredentialID` are only removed if no keys remain for the provider. This prevents orphaned model configurations that reference deleted or renamed credentials. Cascade applies on both `DELETE /admin/api/secrets/keys` (single-key) and `PUT /admin/api/secrets/keys` (batch save).
8.  **Unified Model and Provider Management (amended 2026-11-26, ADR-0090; in force when the owner merges the pull request that carries this text)**: Everything about models is managed on one page, **Models** (`/models`): the models themselves (add, edit, remove, start, stop), every cloud provider's API keys and provider settings, the local engine, routing and the model processes. Settings holds none of it. The dashboard is read-only for models (it shows the running model and how they are used); adding, editing and removing are done exclusively on the Models page. This keeps the earlier rule's purpose — no split between where keys and where models are managed — and ends the later split between the Models page and Settings.
9.  **Secrets Change Notification**: The secrets store publishes an `OnChange` event when credentials are modified. The `AppContext` subscribes to this event and triggers a runtime `Sync()` to ensure credential changes propagate without requiring a server restart.

## IV. Code Standards (The Clean Signal)

1.  **Context Propagation**: Every function performing I/O or network calls MUST accept `context.Context` as its first argument.
2.  **Error Integrity**: Never return raw strings as errors. Always use `fmt.Errorf` with the `%w` verb to maintain the error chain for diagnostic trace-back.
3.  **Failover Clarity**: Distinguish between "Transitional States" (e.g., loading weights) and "Terminal Errors". Fallback logic should only trigger on terminal failures.
4.  **No Dead Code**: Remove unused imports, variables, and functions. Do not leave `_` prefixed variables as placeholders.
5.  **Testing Standards**: Mock the interface, not the implementation. All `RuntimeManager` mocks implement the full interface (`MockManager`). Test the agent loop with real tool providers where possible; mock only the LLM client.
6.  **Stack Boundaries**: A stack is its own Go module under `stacks/<name>/`, outside `backend/`, with a manifest; its only contract with the core is the module `stacks/sdk`. Imports, the SDK, plain data across the boundary, storage, events, configuration, errors, tools and the rule that a stack can never go around a guard are enforced by tests, not review alone. Full terms: [SPEC-016 §IV.6](docs/SPECS/stack-boundaries.md#iv6-stack-boundaries)

## V. Governance (The Living Law)

1.  **Constitution over Convenience**: If a feature requires violating these laws, the law must be formally amended in the Constitution after a security review, rather than bypassed in the implementation.
2.  **Spec-First Development**: Before modifying a subsystem, read its corresponding SPEC (`docs/SPECS/`, cataloged in `docs/INDEX.md`). After implementing, update the relevant spec and amend this Constitution if architectural rules changed.
3.  **No Half-Finished Implementations**: Complete the feature or don't start. Do not introduce stubs, `// TODO`, or feature flags for incomplete *new* work. Preserve unrelated existing TODOs unless the task explicitly addresses them.

## VI. Resource-Aware Orchestration (The Budget Deck)

The full ICU budget system, context length resolution (5-tier), slot persistence, stream interception, and nil-safe operational rules are defined in **SPEC-005** (Resource-Aware Orchestration). All orchestration code must comply with that specification.
