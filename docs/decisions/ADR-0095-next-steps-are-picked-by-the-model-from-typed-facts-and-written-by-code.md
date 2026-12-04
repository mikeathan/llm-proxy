---
id: ADR-0095
title: Next steps are picked by the model from typed facts and written by code
status: accepted
date: 2026-12-02
subsystems: [admin-ui, agent-loop]
supersedes:
superseded_by:
---

# ADR-0095: Next steps are picked by the model from typed facts and written by code

## Context
SPEC-003 2.95 put chips under a chat answer after `network_scan`, written by fixed rules in the tool. Live use (2026-12-02) showed the
weak side of rules: after "Look closer" the only chip left was "Run this scan every night", and a computer check offered nothing. The
owner asked for suggestions that follow the conversation, for capability questions only, without a rule table per tool. A chip's text
becomes the owner's own instruction when sent, so text a device, a page or a file wrote must never reach it, through the model or not.

## Decision
We will let the model **pick** next steps and let code **write** them. A capability tool returns typed facts beside its text
(`models.FactsResult`). After the turn is answered, in an attended web chat where such a tool ran, `chat.Service` makes one short,
tool-free request: the owner's message, the tools that ran, the facts and the actions that fit. The model answers action ids with values;
code keeps a pick only when the action was offered and every value is one of the facts, and writes the chip from the action's template.
The request runs while the turn still holds its run-lane claim and is cancelled by Stop or the next message. There is no fallback to
fixed rules.

## Consequences
Suggestions follow the conversation, and the only thing to maintain is the action table in `core/nextsteps`. A capability chat costs one
extra request of about 300 to 400 prompt tokens (1.6 to 3.9 s on the owner's local Qwen, thinking off); the chat's own request does not
grow, and a chat that ran no capability tool pays nothing. The chips arrive a few seconds after the answer. A failed or unusable answer
shows no chips. A new kind of suggestion needs a table row and facts from its tool. The request is after the answer, so ADR-0005 (no
extra call in front of a run) is untouched.

## Amendment 2026-12-02 (v0.155.0): file chats get fixed steps only, and more capability tools

The owner chose fixed steps after a file chat: a file or folder name can be written by an agent, so it never reaches a chip.
`list_directory` is a capability tool and `read_file` is not (it runs in many chats about something else, and each capability chat costs a
pick call). The radio digest, reminders and newsroom tools and `get_network_info` joined with fixed steps of their own; a topic shared
only by the two local checks lets each follow the other without the secrets check following the network audit (SPEC-003 2.99).

## Amendment 2026-12-02 (v0.153.0): topics, facts the model read, and a visible wait
The first live use showed three gaps. A secrets check was followed by network steps, because the only actions left were off topic and
the model picked the least bad. An "Explain" chip named an audit finding the model never read: the result was over the agent's result cap
and was cut in the middle, while the facts came from the whole list. And the chips arrived seconds after an answer that looked final, so
the owner thought there were none. Now each capability tool and each action has topics, and an action is shown only on the topic of a
tool that ran (no action left, no request); a list tool fits its own output to the cap and reports facts only for what it listed, and the
agent drops the facts of any result still over the cap; an explain step names where its finding came from; and the server says steps are
coming before the request and always ends that wait. A model can still pick badly inside a topic; the prompt says an unrelated step is
worse than none.

## Alternatives considered
- **More fixed rules per tool** — what 2.95 did; the owner rejected the upkeep and the lack of fit.
- **A tool the model calls to end its turn with suggestions** — the repo removed a completion tool for the same reasons (ADR-0003):
  models forget it, batch it or mangle it, and it costs another turn.
- **Free text from the model as chips** — injected text from a tool result could become the owner's instruction.
- **Fixed rules as a fallback** — two sources of chips, more noise; the owner chose none.

## Links
- Amended by [ADR-0106](ADR-0106-a-fix-the-assistant-can-see-is-drafted-at-once-as-a-card-for-the-owner.md) (2026-12-04): a fixed step after a cut source read
- Amended by [ADR-0100](ADR-0100-next-steps-follow-the-owners-services-and-a-source-draft-adds-reads.md) (2026-12-03)
- Plan: [`assistant-ui/model-picked-next-steps.md`](../PLANS/ARCHIVE/assistant-ui/model-picked-next-steps.md) (spike results)
- SPEC-003 2.96 ([`discovery-panel.md`](../SPECS/discovery-panel.md))
- [ADR-0003](ADR-0003-natural-completion.md)
