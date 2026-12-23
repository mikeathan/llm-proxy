---
status: proposed
date: 2026-12-23
last_reviewed: 2026-12-23
related_specs: [SPEC-001, SPEC-008]
constitution_references: [II.3, II.15, I.5]
related_plans: [solid-assistant-builds-handoff-2026-12-23, widget-builds-any-model-handoff-2026-12-23]
evidence: Owner, 2026-12-23 - "how can we make it solid ... even if we have to rewrite and rethink the whole process". Journal of llm-proxy.service since 2026-11-01; outside sources below, read 2026-12-23.
---

# Solid builds from a chat: panels, scripts, widgets

**Status:** proposed. Nothing here is built. It continues ADR-0172 (a panel is drafted by naming its tool).

## What the evidence says
- **Writing the code is not what fails.** `script build dry run` in the journal: 17 scripts, 13 ran on the first try, the other 4 (empty answer) on the second.
- **Asking for the build is what fails.** `propose_script_source` since 2026-12-01: LFM2.5 5 of 10, Qwen3.6 24 of 33, deepseek 6 of 6; the refusals read were mostly a wrong JSON path.
- **No logged script needed code.** Every request the journal shows is "the N largest", "a table of" or "list these values". One script is saved: the top 5 films by play count. A caveat: few requests, some of them our own trials.
- "Ran" is not "right": a dry run cannot see a wrong sum.

## What others do
- **A field study of 39 local models on one agent** (arXiv 2609.21341): most lost runs had done the work and failed on the shape of a call. Better refusal texts did not help; accepting the unambiguous shapes did (six models, +6 to +21 of 30). The authors say the figures are observations, not an effect size.
- **OpenCode** (`packages/core/src/plugin/tool-input-repair.ts`) and **Hermes Agent** (`tools/arg_coercion.py`) repair a call against its schema before it runs, only where one reading is possible.
  Read in full 2026-12-23: both wrap one item into a list, neither takes a list of one apart where text is wanted; OpenCode also drops arguments a closed schema lacks; neither splits `a, b`.
- **Claude Code** (its `CHANGELOG.md`): repairs lists and objects sent as text, and names every wrong argument at once. **Codex** (`codex-rs/core/src/tools/handlers/mod.rs`, `parse_arguments`): no repair, the
  parser's error goes back to the model. **OpenAI's API** (strict function calling): the model is held to the schema while it writes, on their own servers.
- **Hermes blueprints** (`cron/blueprint_catalog.py`): ready automations with a few typed slots; nobody types a schedule expression.
- **Cloudflare Code Mode, Anthropic code execution with MCP, Hermes `execute_code`**: the model writes code against real, generated definitions. It fits our figures (code works, calls fail). Their scripts call tools while they run; ours must not (the owner approves fixed calls, ADR-0156).
- **Repair loops** (arXiv 2604.10508, 2604.21950): running the code and returning the error helps, mostly in the first two rounds; wrong logic is rarely repaired. We already stop at two.

## Design
1. **Sort, top and totals without code.** The simple form gets `sort`, `top` and `total` (sum, average, count, min, max), named by the answer's keys, done by our code in a panel piece.
2. **A script names its tools, never paths.** `propose_script_source` takes the request and up to 4 tools with arguments. Code calls them and gives the builder the values that are there with their places. `fields` stays accepted.
3. **One repair step for every tool call**, before validation, only where the schema leaves one reading (text for a number, JSON in a string, one item for a list, a list of one for a text). The guardrails must read the repaired call (learnings `agent-loop.md`, 2026-12-23). It reverses "a one-item list stays refused": owner decision.
4. **Widgets from ready layouts first** (gauge, counter, steps, comparison, chart): the model picks one and fills its slots; free code stays for the rest.
5. **The owner sees the result beside the request** before adding it, since no check sees wrong logic.
6. **A release gate with real models.** `TestPanelEval` grows to scripts and widgets, on each model in use. Refused calls keep their arguments, so a new shape is seen the first time.

## Order
1. Baseline: the eval for scripts on LFM2.5 and Qwen3.6. 2. Design 1. 3. Design 2 (ADR). 4. Design 3 (ADR). 5. Design 4 on one layout, measured against free code before more are made. Design 6 grows with each.

**Accept:** for each kind, at least 9 of 10 chats end with a card that answers the request, on both local models, read by a person and not only counted.

## Not chosen
- More or better refusal texts: tried for weeks (learnings `mcp.md`, 2026-12-23).
- More repair rounds: little gain after two.
- Scripts that call tools themselves: takes the approval of fixed calls away.
- A cloud model for every build: hides the fault, and the owner wants local models to work.

## Remaining Work
Everything above. Owner decisions: the order, and design 3.
