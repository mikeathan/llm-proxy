---
status: approved
date: 2026-11-20
last_reviewed: 2026-12-17
related_specs: [SPEC-006, SPEC-008, SPEC-001, SPEC-007]
constitution_references: [I.1, II.3, III.3, IV.6, V.2]
related_plans: [feature-builder-tier-a-design.md, feature-builder-examples.md, ../automation/chat-to-automation.md, mcp-in-agents-stack.md, standing-goals.md, ../autonomy/autonomy-roadmap.md]
evidence: 2026-12-17 investigation (read only, nothing run or built; see the section below). Read 2026-11-20 - CONSTITUTION II.3 (sandbox isolation, guarded programs), III.3 (workspace jail), ADR-0006, ADR-0028, ADR-0032 (rejects Go plugin and WASM as in-process plugins, parks a process boundary), ADR-0051, ADR-0069 (MCP, stdio out of scope), stacks/sdk manifest, delegation.json. 2026-11-29 - owner decisions D1 and D6 (below); ADR-0032 re-read for the Tier D wording. Nothing was run or built.
---

# Feature Builder — the owner asks, the service builds a feature for itself

**Status:** approved for **Tier A only** (2026-11-29). Tier D is a design direction, **not approved to build**: see "When to ask the owner again".

## What the owner asked for

A user asks the assistant for a feature; the service builds it with whichever model is configured (local or a provider), and the result is
reloaded in the UI and used in the service. Earlier answers: requests and progress live in a **backlog list in the UI**, started from the UI,
chat or Telegram; the build host is **vertex**.

**Owner decision 2026-11-29 (D1):** do **Tier A** now. A feature the agent builds for the service is an **internal plugin that runs inside the
service** (Tier D), not a separate program and not a pull request. The two earlier options (a plugin as its own process, a code change proposed as
a PR on a clone) are **dropped** from this plan; if either is wanted later it is a new proposal, not a revival of this one.

## Ground truth: why this is hard here

| Fact | Source |
|---|---|
| Agent file access is jailed to the workspace; the repo is outside it | Constitution III.3 |
| No raw `os/exec` for agent work; code runs in the sandbox. A *guarded program* is a **known binary** with arguments built in code | Constitution II.3 |
| Stacks are **compiled in**; the SDK is the only thing they import. **Go `plugin` and WASM were rejected as in-process plugins** (Go plugins need identical toolchains and cannot unload; WASM cannot do raw sockets); a process boundary is "parked" | ADR-0032 |
| A stack can offer tools learned at run time (`DynamicTools`); MCP servers are such a source, over HTTP, trust Ask by default | ADR-0069, `stacks/sdk/manifest.go` |
| Helper agents have no file access | ADR-0006 |
| Dashboard cards are frontend code (`frontend/src/constants/dashboard.ts`); a plugin cannot add a new kind of card without a build, but can feed an existing kind | repo (file read in part) |
| The local model overflowed at 16k on breadth tasks; whether it writes working plugin code is untested | ADR-0006 evidence; **assumption** for code |
| The repo rule: no commit, push, branch or PR without the owner's approval | AGENTS.md |
| `CreateAutomation` → `validateAutomation` → `MutateConfig` → `dispatcher.Register` is the one create path; its duplicate-name bug was fixed (Phase 0 of chat-to-automation) | `../automation/chat-to-automation.md` |

## The two tiers that remain

| Tier | What it is | Live without a rebuild? | New constitutional ground? | Status |
|---|---|---|---|---|
| **A. Declarative feature** | The assistant turns a request into a draft automation, task file, playbook or watch topic (no code). The owner reviews it before anything is saved | Yes | No: today's create path plus the owner's review | **Approved: build now** |
| **D. Internal plugin** | The assistant writes a small plugin (a manifest plus scripts in a restricted language the service interprets); the service validates, tests and loads it live; its tools join the assistant's and its card appears in the UI | Yes | **Yes** (an ADR and a Constitution amendment) | **Design only; not approved to build** |

## Tier A — what to build

"Build this" in chat, the UI or Telegram becomes a **draft**, never a saved thing: the assistant picks the right kind (automation, task file,
playbook, watch topic), fills it, shows it, and the owner saves it through the existing create calls. It shares the trace extraction and
least-privilege defaults of `../automation/chat-to-automation.md` (build once). It also writes one line per request it **could not serve as
data** (what was asked, why no declarative kind fits) to a small log: that log is the evidence the Tier D gate below needs.

Phases (each ends with its own acceptance check; details are settled in a task plan before code, per AGENTS.md):

A0. **Plan the slice** (written and rewritten 2026-11-29 after the owner's review: [`feature-builder-tier-a-design.md`](feature-builder-tier-a-design.md) and [`feature-builder-examples.md`](feature-builder-examples.md); they widen Tier A from drafts to an assistant that acts, shows what it may do and asks for grants; the owner approved them and answered G1 to G5 on 2026-11-29; handoff: [`feature-builder-tier-a-handoff-2026-12-02.md`](feature-builder-tier-a-handoff-2026-12-02.md)). Read `chat-to-automation.md`, the automation create path and the Newsroom watch path; pick the kinds Tier A covers first and the
    smallest shape (draft endpoint, assistant tool, UI entry). *Accept:* a short plan in this folder; no code.
A1. **Draft and review.** A tool or endpoint that returns a draft and writes nothing; the UI shows it in the existing form. *Accept:* a request produces a
    draft the owner can edit and save; a refused or unclear request says why.
A2. **Request log.** Requests Tier A cannot serve are recorded with a reason. *Accept:* the owner can read the list; it holds no secrets (V.2).
A3. **Docs.** SPEC row, hub capability row, learnings line.

## Tier D — the direction (design only)

The plugin is data plus scripts, never a compiled or OS-level program:

- **Shape.** A folder in the data directory: a manifest (name, tools, settings, card layout, the **capabilities it asks for**, such as "fetch from
  one named host", "store up to N MB") and scripts in a restricted language run by an interpreter inside the service (Starlark or a vetted WASM
  runtime; either is a **new dependency and needs the owner's approval first**).
- **No ambient access.** The interpreter has no file, process or socket functions. A plugin can call only the host API the service hands it
  (for example `http_get`, `store.read/write`, `log`, `emit_card`). `http_get` goes through the guarded dial and the operator's egress grants;
  everything fetched is untrusted text (V.2). A plugin can never widen its own permissions.
- **Limits.** CPU time, memory and call count per run; a runaway plugin is stopped. Storage is a private folder with a size cap.
- **UI.** The card is drawn by a generic renderer the frontend already ships (table, list, text, number); the plugin supplies data, not frontend code.
  A new kind of UI is a core change, not something the agent invents.
- **Install gate.** The owner sees the manifest (the capability list), the source and the test result, and approves once; a code change needs approval
  again. Plugin tools go through the guardrail engine with trust **Ask** until the owner promotes them (ADR-0069).
- **Load and unload.** Loaded live, unloaded on switch-off; its data folder is kept until the owner deletes it.
- **What the owner accepts.** Plugins can do only what the host API allows. The interpreter and the host functions become the attack surface. An ADR
  and a Constitution II.3 amendment are needed. Whether our models write correct plugins is **unmeasured**.

## When to ask the owner again (the gate for Tier D)

**Do not start Tier D work, including its ADR, a dependency choice or an eval harness, on the strength of this plan alone.** Stop and ask the owner
for a decision when **any** of these is true, and bring the evidence:

1. Tier A has shipped and has run for a while: show the request log (A2): how many requests it served, how many it could not and why. Ask whether
   the unserved ones justify D.
2. The owner asks for a feature Tier A cannot serve (a new tool, a new data source, a card).
3. Someone proposes adding a dependency (an interpreter or runtime) or amending Constitution II.3 for plugins.
4. An investigation turns up something this plan did not foresee (a new kind of plugin need, a security finding, a cheaper way). The owner decides
   whether to investigate further or change the plan; the agent does not decide alone.

When asked, offer: (a) the evidence, (b) the cheap next step (the eval below, which needs no service code), (c) what each choice commits the owner to.

## Decisions

| # | Decision | Answer |
|---|---|---|
| D1 | Which tier is the goal? | **A now (2026-11-29).** The target for the rest is an internal plugin (Tier D), gated as above. Separate-process plugins and PR-on-a-clone are dropped |
| D2 | May the process-boundary park in ADR-0032 be reopened? | Not asked, and rung 3 does not need it: the park is about running a *stack* as its own process for privilege (ADR-0032, "Parked, not built"); a short-lived jailed child with no network is what `progexec` and the agent terminal already run (read 2026-12-17) |
| D3 | Whose model builds? | **Answered 2026-12-17 (R2), see the R2 row.** Cloud for scripted-source code, local for Tier A drafts |
| D4 | May a plugin reach the network? | **Answered: no (R3).** A named host would be a new proposal |
| D5 | Live reload or restart? | Live, for Tier D (data and scripts, no rebuild) |
| D6 | Is Tier D approved to build? | **No.** Needs the gate above |
| R5 | Is rung 3 approved to build? | **Owner, 2026-12-18: yes** ("lets do rung 3"), with **local models as the builder for now (LFM2.5-24B-A2B or Qwen3.6 35B A3B)**, and the advisor deciding the open questions. This answers D6 for rung 3 only (rung 4 and Tier D beyond rung 3 stay not approved) and confirms R2a. Built in the order of [panels-rung3-scripted-source.md](panels-rung3-scripted-source.md); the runner is not deployed until the owner's root checks pass (`scripts/check-sandbox-under-unit.sh`, the helper tests) |
| R6 | May rung 3 get an SDK port to run a script? | **Owner, 2026-12-18: yes, "for the new sdk port script, assuming thats safe"**, the advisor deciding the rest. Safety was checked before wiring (ADR-0152 amendment): a narrow request, bounds, a 2-run limit, the port always given, fixed sentences, and the `/proc` test (a script reads a command line, nothing that holds a secret). The unit check and the helper tests (root) still gate any deploy |
| R2b | Which model builds, and when? (amends R2, R2a) | **Advisor, 2026-12-18, under the owner's "use advisor for decisions":** the owner's chosen assistant model builds (no separate role yet; the resident local model, no swap), as a background job that waits for the model's lane and yields to a chat. Both local models passed D0. ADR-0152 "Where the code is written" |
| R2 | Which model writes scripted-source code? | **Owner, 2026-12-17: a configurable builder role, defaulting to a cloud provider when one is configured** (the model and provider are chosen on the Models page, Constitution IV.8, never hard-coded). A model is offered for code only after it passes the D0 eval. Local stays for Tier A drafts. With no cloud provider configured, scripted sources say "unavailable" and **never silently fall back to local**. Local is unmeasured for code; no GPU eval window. **The builder sees only the shape of a source (keys and types), never its values**, so no owner data goes to the provider and fetched text never reaches the builder as instructions. Costs accepted: cloud tokens on every build, a provider key, the source's shape sent to that provider. *Checked: no Constitution item restricts cloud use; the existing model-selection mechanism for a role is still to be named in the task plan* |
| R2a | Amendment to R2: which model builds while no cloud key exists? | **Owner, 2026-12-17: the local model, for testing, for now** (no cloud API key can be given). The builder role is set to a local model on the Models page by the owner's explicit choice, so "never silently fall back to local" still holds. The local model's code quality stays unmeasured and is not a reason to offer scripted sources before D0 passes; no GPU eval window is proposed |
| R3 | May a script reach the network? (= D4) | **Owner, 2026-12-17: no** (the recommendation). Scripts get no network and no secrets; data comes in through a guarded source and the owner's egress grants. A named host is a new proposal, not part of this plan |
| R4 | May rungs 1 and 2 start? | **Owner, 2026-12-17: yes.** Each rung gets its own task plan first (AGENTS.md); a new piece kind or `propose_panel` field still needs the owner's approval of the ADR-0097 amendment before code |
| R1 | Is rung 3 (scripted source in the existing sandbox) the Tier D direction, replacing the interpreter? | **Yes (owner, 2026-12-17).** This **amends D1**: the Tier D plugin is a data-only manifest plus a script run as a short-lived jailed child process, not an interpreter inside the service. It is a new proposal under D1's own rule, not a revival of the dropped separate-process tier. **Linux only** (the jail is Landlock; the runner refuses to start unconfined, so no scripted sources on macOS or a kernel without Landlock). Still **not approved to build**: R2, R3, R4 and the D0 eval come first |

## Phases if the gate is passed (not scheduled)

D0. **Eval**: ten small plugin requests scored by tests, with each configured model. *Accept:* a numbers table in `docs/audits/`.
D1. **Design**: an ADR (restricted-language plugins), the Constitution II.3 amendment, the host API and capability list, the dependency choice. *Accept:* the owner accepts the ADR.
D2. **Runner**: manifest validation, interpreter, host API, limits, load and unload. *Accept:* escape tests (read a file, run a program, open a socket, call a host not granted, loop forever, allocate without limit) fail every time.
D3. **Install gate and UI**: approval screen, generic card, backlog, switch off, remove.
D4. **Docs**: SPEC, hub, ADRs, learnings.

## Risks

Model-written code runs inside the service's own process: a flaw in the interpreter or a host function is reachable by model output, so the host API
stays small and every function is tested as hostile input. Prompt injection: a fetched page steers the builder, so fetched text never becomes plugin
instructions. A plugin that fetches code or data it then evals is blocked by the missing `eval`/import of remote text. Cost: a coding run is long and
uses cloud tokens. Tier A's risk is small: a draft the owner reads, saved by the existing path.

## Investigation 2026-12-17: what else can the agent add to the service

Owner request: panels work; investigate what else the agent can be asked to add (dashboard cards, windows, stacks), sandboxed, with the UI/UX. This is the gate's item 2 firing. **Evidence: code and docs read only; no live agent build, no model run.**

**Today (verified in code/ADRs).** Panels: six typed pieces (`frontend/src/domain/panels.ts:29`), draft by `propose_panel`, owner approves in a chat card or the Panels builder (ADR-0097, ADR-0147). Pictures: svg/mermaid/scene canvas cards drawn as `<img>`, image card (ADR-0124, ADR-0145). Boards are data: sections of columns of cards, server-validated (ADR-0144). Sandbox: Landlock FS jail, TCP denial, seccomp Unix-socket denial (`backend/internal/platform/sandbox`, `progexec`); the agent terminal already allows `python3`/`node` inside it.

**Ladder of what the agent could add (cheapest first).**

| Rung | The agent adds | New code runs? | Needs |
|---|---|---|---|
| 1 | New piece kinds (gauge) and a fixed compute step: thresholds, "changed since yesterday", alert at >N% | No (fixed code) | Closes the logged BUILD gaps (examples #22, #23, #29). A new kind or `propose_panel` field changes the P4 contract and schema size: ask first (ADR-0097 amendment) |
| 2 | A whole board: several panels plus layout drafted as one card | No | Board-level draft and its UX |
| 3 | **Scripted source**: a small Python/JS transform in the workspace. The service fetches through a guarded source and pipes JSON in; the script runs in the existing jail with no network and no secrets; its JSON out feeds typed pieces | Yes, child process | An ADR and the II.3 wording; D0 eval; ADR-0032's parked process boundary reopened |
| 4 | Interactive widgets: HTML/JS in a sandboxed iframe (no same-origin, data by `postMessage`) | Yes, in the browser | CSP review; riskiest, because the admin API can run code as the service user (I.5). **Built 2026-12-22** (ADR-0159), with approved readings pushed in one way (ADR-0160) |
| 5 | Real code (new tools/stacks) as a PR | n/a | Dropped by D1 |

**Rung 3 replaces the interpreter idea of Tier D.** It needs no new dependency (no Starlark or WASM), uses the sandbox already in the core, and fits II.3 (untrusted code inside Sandboxing). ADR-0032 rejected in-process plugins, not a child process. A transform with no network and no secrets cannot leak what it never sees. The UI stays the generic typed renderer: the agent supplies data, never frontend code.

**UX shape (not mocked).** Ask in chat, the agent drafts, a card shows the capabilities asked for, the source and a test result, the owner approves with the passphrase, the card appears. This reuses the propose_panel card and the Panels builder. Open question: where built things live and how the owner sees, disables or deletes them (the Panels page is the natural home).

**Risks found.** macOS has no file jail, and a Linux kernel without Landlock falls back to unconfined (`docs/learnings/guardrails.md`): a script runner must refuse to start unconfined, as `progexec` does. `/proc` is readable by a same-user child: scripts get an empty environment, and this needs a check. Model quality at writing transforms is **unmeasured**. A new sandbox feature must pass `scripts/check-sandbox-under-unit.sh` before deploy (the v0.55.0 seccomp failure, `docs/learnings/network-audit.md`).

**Recommendation (not yet decided by the owner).** Build rungs 1 and 2 as ordinary Tier-A-style work (no constitutional change). Run D0 for rung 3 in parallel, on a cloud model (not a GPU eval window). Hold rung 4 until rung 3 has run for a while.

**R1 answered 2026-12-17: yes.** Rung 3 is the Tier D direction and replaces the interpreter idea (recorded in the Decisions table; D1 amended). Consequences accepted: an ADR for scripted sources; a SPEC clause for II.3 (the Constitution digest branch `docs/constitution-digest-and-spec-terms` moves II.3's terms to SPEC-015 `runtime-and-data-terms.md`; that file is not on `main` yet, so cite `CONSTITUTION.md:148` until it merges; `CONSTITUTION.md:148` already requires untrusted scripts to run in Sandboxing, so a Constitution amendment is probably not needed; **confirm by reading the SPEC section before the ADR**); a runner with CPU, memory, time and output caps, an empty environment and a refusal to start unconfined; `scripts/check-sandbox-under-unit.sh` before deploy; Linux only. The yes **depends on R3 = no network and no secrets for scripts**.

**UI/UX requirement (owner, 2026-12-17): clean, professional.** The approval card and the Panels page for built things reuse the `propose_panel` card and the Panels builder (no new visual language). The card states the capabilities asked for in plain words, then the source and the test result, readable at a glance; enable, disable and delete live on the Panels page. Load `.agents/rules/frontend-vue-engineer.md` and run `npm run test:visual` when this is built.

**R2 answered 2026-12-17** (Decisions table): configurable builder role, cloud by default, the builder sees the shape of a source and never its values, no silent local fallback.

**R3, R4 and R2a answered 2026-12-17** (Decisions table): no network for scripts, rungs 1 and 2 may start, the local model builds for now.

**No owner decision is open on R1 to R4.** The next gates are the ADR-0097 amendment (only if a new piece kind or `propose_panel` field is needed) and D0.

## Remaining Work

Tier A is built and merged (A1 to A7, #356), and so is the step that replaced "Tier D first": sources and panels (#357, #358; [sources-and-panels.md](sources-and-panels.md)), where no model-written code runs. What is left is the owner's live checks, in [the handoff](feature-builder-tier-a-handoff-2026-12-02.md). Tier D: nothing until the gate. No owner decision waiting on R1 to R4 (all answered 2026-12-17); next are the rung 1 and 2 task plans and the ADR-0097 amendment.

**2026-12-17:** investigation above is written; no code. Next: R1 to R4 are answered. On yes: task plans for rungs 1 and 2 (first file: `frontend/src/domain/panels.ts`, `docs/PLANS/cross-cutting/feature-builder-examples.md` #22/#23/#29 for acceptance); D0 eval design for rung 3 (`docs/audits/`). Tier D stays not approved.

**2026-12-18:** rungs 1 and 2 are built and committed on `docs/r1-scripted-source-direction` (not pushed); D0 eval design written, not run. Next: the owner's merge and live checks ([handoff](feature-builder-rungs-1-2-handoff-2026-12-18.md)). Rung 3 and above stay not approved.

**2026-12-18 (later):** rungs 1 and 2 merged (#474). D0 built and run once: `deepseek-v4.1-flash` (OpenCode Go, owner's choice) meets the proposed bar, 10 of 10 ordinary cases, 0 safety fails ([results](../../audits/2026-12-18-scripted-source-eval-d0-results.md)); the jail was never tried by the model, and **it does not stop a UDP datagram**, so R3 (no network for scripts) needs a socket denial before a runner is built. Rung 3 is still not approved. Owner decisions waiting: is the bar right, is one model on small cases enough to go on to the rung 3 ADR, and a second model or looser wording first.

**2026-12-18 (UDP):** the UDP gap above is closed on branch `feature/d0-eval-and-udp-deny` (SPEC-006 1.15, pitfall 96): a network-off child is refused every IP socket. Verified with everything a non-root run can show; **not** yet under the real unit (`scripts/check-sandbox-under-unit.sh`, needs root) nor on the privileged helper's root-only actions. R3 (no network for scripts) now holds for a runner built on `isolation` with `NoNetwork`, once those two checks are done. Rung 3 is still not approved.
