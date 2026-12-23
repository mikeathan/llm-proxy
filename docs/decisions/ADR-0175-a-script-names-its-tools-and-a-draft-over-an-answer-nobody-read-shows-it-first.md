---
id: ADR-0175
title: A script names its tools and never paths, and a draft over an answer nobody read shows it first
status: accepted
date: 2026-12-23
subsystems: [mcp, agent-loop]
supersedes:
superseded_by:
---

# ADR-0175: A script names its tools and never paths, and a draft over an answer nobody read shows it first

## Context
A script over tool calls (ADR-0156) asked the model for a name, a server, the server's own tool name, the arguments and a JSON path for each value. Most refused drafts in the journal were a wrong path. The builder
already gets the shape of the whole input: every key and type. The paths told it nothing new; their real use was to catch an answer that did not hold what was asked, such as a server's "which one do you mean?".
The owner asked (2026-12-23) whether the assistant should ask them when it does not know what they meant.

## Decision
- **A call is a tool, named as in the chat's list, and its arguments** (`settleCalls`, `script_call_names.go`). The server, the call's name in the input and the places of its values follow from it. `name`, `server`
  and `fields` are still accepted, and fields that are given are checked as before; they are no longer in the schema.
- **A saved source is a tool like any other.** One read of one source stays a script over that source (no passphrase, can be restored). A source beside other calls is a script of kind `mcp-calls`: step-up save.
- **A draft over a whole answer needs the chat to have seen the answer to that very call** (`seen_answers.go`). If it has not, nothing is drafted: the model is shown the start of the answer, and told to use the name
  the owner's words fit, or to ask the owner which one. The same draft made again goes ahead. This holds for scripts, panels and boards; a piece with a path is checked by its path instead.
- **The builder is the second line.** It is told how an answer without a reading looks and to reply that it cannot. An answer with no value in it at all is refused before the build.
- **The card shows every call or is not shown.** Saving approves the calls, so a card with a call it cannot read is dropped whole, as one with unreadable lists is.

## Consequences
- The dependence check of ADR-0156 has nothing to test for a call without fields and is skipped; declaring every value would be wrong, since a script rightly ignores most. Units come from the names a script prints.
- The definition of `propose_script_source` is about 900 characters shorter, in every chat.
- What a chat has seen is kept per service, not per chat, for an hour, as keys and never answers. Another chat's look can let a draft through; the builder's check stands behind it.
- A request that is vague in words only, with no tool to show it, still rests on the assistant's own rule to ask (`UNSURE` in the general profile). The eval measures it.

## Alternatives considered
- **List the answer's values and their places for the builder** (the plan). The shape already does.
- **Find a question by its words** ("ambiguous", "candidates"). No list of words fits every server.
- **Show every answer before every draft.** One more round for each draft, also where the model has just read it.
- **Ask the owner whenever a name does not match exactly.** "Rain sensor" and `rain-sensor` are one thing; asking about it is a nuisance.

## Links
- Amends ADR-0156. SPEC-008 2.52; ADR-0172; ADR-0174; plan `docs/PLANS/cross-cutting/solid-assistant-builds.md`; learnings `mcp.md` 2026-12-23.
