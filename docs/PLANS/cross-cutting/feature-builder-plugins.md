---
status: approved
date: 2026-11-20
last_reviewed: 2026-12-03
related_specs: [SPEC-006, SPEC-008, SPEC-001, SPEC-007]
constitution_references: [I.1, II.3, III.3, IV.6, V.2]
related_plans: [feature-builder-tier-a-design.md, feature-builder-examples.md, ../automation/chat-to-automation.md, mcp-in-agents-stack.md, standing-goals.md, ../autonomy/autonomy-roadmap.md]
evidence: Read 2026-11-20 - CONSTITUTION II.3 (sandbox isolation, guarded programs), III.3 (workspace jail), ADR-0006, ADR-0028, ADR-0032 (rejects Go plugin and WASM as in-process plugins, parks a process boundary), ADR-0051, ADR-0069 (MCP, stdio out of scope), stacks/sdk manifest, delegation.json. 2026-11-29 - owner decisions D1 and D6 (below); ADR-0032 re-read for the Tier D wording. Nothing was run or built.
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
| D2 | May the process-boundary park in ADR-0032 be reopened? | Not asked: no tier here needs it |
| D3 | Whose model builds? | Open; recommendation: a cloud model for plugin code, local for Tier A drafts. Decide at the gate |
| D4 | May a plugin reach the network? | Recommendation: no by default; one named host at a time, by the owner's grant. Decide at the gate |
| D5 | Live reload or restart? | Live, for Tier D (data and scripts, no rebuild) |
| D6 | Is Tier D approved to build? | **No.** Needs the gate above |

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

## Remaining Work

Tier A is built and merged (A1 to A7, #356), and so is the step that replaced "Tier D first": sources and panels (#357, #358; [sources-and-panels.md](sources-and-panels.md)), where no model-written code runs. What is left is the owner's live checks, in [the handoff](feature-builder-tier-a-handoff-2026-12-02.md). Tier D: nothing until the gate. Owner decisions waiting: D3 and D4 at the gate.
