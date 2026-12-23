---
status: partial
date: 2026-12-23
last_reviewed: 2026-12-23
related_specs: [SPEC-001, SPEC-008]
constitution_references: [II.3, II.15, I.5]
related_plans: [solid-assistant-builds-handoff-2026-12-23, widget-builds-any-model-handoff-2026-12-23]
evidence: Owner, 2026-12-23 - "how can we make it solid ... even if we have to rewrite and rethink the whole process". Journal of llm-proxy.service since 2026-11-01; outside sources below, read 2026-12-23.
---

# Solid builds from a chat: panels, scripts, widgets

**Status:** partial. Designs 1 (ADR-0174), 2 (ADR-0175) and 3 (ADR-0173) are built, not merged. It continues ADR-0172 (a panel is drafted by naming its tool).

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

7. **Ask the owner with choices** (built 2026-12-23, ADR-0176). See the next section.

## Asking the owner
**What the others do** (their code, read 2026-12-23):
- **OpenCode** (`packages/core/src/tool/plugin/question.ts`): a `question` tool with a list of questions, each with a header, options and `multiple`. The run waits on a form; "type your own answer" is added by the client. The answer comes back as
  the tool's result. A dismissed question ends the step and is not shown to the model as an answer.
- **Hermes Agent** (`tools/clarify_tool.py`): a `clarify` tool, at most 5 questions with 4 choices each, also blocking. Blank choices are refused, and an answer is `answered`, `skipped` or `unanswered`, so no answer is never read as a yes.
  It is refused where nobody is there to answer.
- **Neither finds doubt in code.** The model decides to ask. The only steering is prompt text, given to some models by name: Hermes tells them to act when there is an obvious reading, to look up what a tool can find, and to ask only when the
  answer changes which tool is called (`agent/prompt_builder.py`); OpenCode says "when the request is vague, use the question tool" in one model's prompt (`trinity.txt`).

**What we have:** the `UNSURE` rule (ask one clear question, in words), and since ADR-0175 a stop in code when a tool answers with "which one?". `may_ask` of a profile was only shown in the settings.

**Built** (ADR-0176, after the owner said yes to the mock): a tool `ask_owner` with one `question` and 2 to 6 `choices`, drawn in the place of the answer with a button for each choice.
- It **ends the turn** and does not wait: a waiting run would hold the model's lane. A press sends the choice as the owner's next message, and typing any other answer needs nothing new.
- Offered only where the profile has `may_ask`, so never in an automation. This gives the flag its meaning.
- Questions and choices are the model's text: drawn as text, bounded, blank or double ones refused.
- It costs about 500 characters in every chat; `TestToolRoomEval` holds. An 8,192-token chat has no room for it and asks in words.
- **Accept:** `which one` and a new case of a vague request ask in at least 9 of 10 on each model, and the clear cases (`top`, `join`, the panels) never ask.
- **Measured:** the cloud model, 5 runs a case: the vague request asked with choices 5 of 5; `which one` showed both sensors 5 of 5; the clear cases never asked. The local models are not measured.

## Order
1. Baseline: the eval for scripts on LFM2.5 and Qwen3.6. 2. Design 1. 3. Design 2 (ADR). 4. Design 3 (ADR). 5. Design 4 on one layout, measured against free code before more are made. Design 6 grows with each.

**Accept:** for each kind, at least 9 of 10 chats end with a card that answers the request, on both local models, read by a person and not only counted.

## Not chosen
- More or better refusal texts: tried for weeks (learnings `mcp.md`, 2026-12-23).
- More repair rounds: little gain after two.
- Scripts that call tools themselves: takes the approval of fixed calls away.
- A cloud model for every build: hides the fault, and the owner wants local models to work.

## Remaining Work
Designs 4 and 5, and the release gate's numbers on the local models (with the asking cases).
