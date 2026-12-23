---
id: ADR-0176
title: The assistant asks the owner with choices, and asking ends the turn
status: accepted
date: 2026-12-23
subsystems: [agent-loop, mcp]
supersedes:
superseded_by:
---

# ADR-0176: The assistant asks the owner with choices, and asking ends the turn

## Context
A request can have several readings ("a panel with the bedroom temperature", and two bedrooms). The profile's `UNSURE` rule has the model ask in words, and ADR-0175 stops a draft over an answer nobody read. The owner asked (2026-12-23)
whether asking should be the normal path, and agreed to a card with a button for each choice. A profile's `may_ask` was only a word in the settings: no code read it.

## Decision
- **A tool, `ask_owner`**: one `question` and 2 to 6 short `choices`. The model decides to ask; the code never guesses that a request is unclear.
- **Asking ends the turn.** The question with its choices becomes the turn's answer, in the conversation as text. The owner's next message is the reply: a press sends the choice, and typed words work as always. Calls after it in the same
  step do not run and are answered so. The run holds no lane while the owner thinks.
- **Offered only where somebody can answer**: a profile with `may_ask`, in a chat, never in an unattended run, an automation, a helper or a plan. A connector chat has it too: there the choices are a list in the message.
- **A question that cannot be shown is refused, never cut**: empty, too long, too few or too many choices, or the same one twice. Marks that hide or reorder text are removed.
- **The screen reads the question from the turn itself** (the `ask_owner` step and the answer's fixed form), so there is no card event and nothing more to store. Buttons are drawn only under the last turn; after that the question stays alone. The words are drawn as text, and
  a press goes to the assistant without being read as a slash command.

## Consequences
- The form of the text (`ownerQuestion.text`, Go) and its reader (`utils/assistant/ownerQuestion.ts`) must change together. Both say so.
- The tool costs about 500 characters in a chat's tools. A chat on an 8,192-token window does not get it (`droppedOnSmallWindow`) and asks in words.
- A turn that ended in a question offers no next steps, and the question is left out of an automation made from the chat.
- How often a model asks is its own. `TestScriptEval` measures both sides: a vague request must be asked about, and a clear one must not.

## Alternatives considered
- **Wait inside the run for the answer** (OpenCode's `question`, Hermes Agent's `clarify`). A waiting run holds the local model's lane, and a restart loses the question.
- **A card event kept with the conversation**, as the drafts have. The turn already holds all of it; a second copy could disagree with the first.
- **Turn any question in an answer into buttons.** That reads intent from words; no rule fits every model and language.
- **Several questions in one call.** More to fill in at once, and a small model's calls get longer. One question at a time is enough.

## Links
- SPEC-001 1.31, SPEC-012 1.15; ADR-0175; plan `docs/PLANS/cross-cutting/solid-assistant-builds.md` ("Asking the owner"); learnings `agent-loop.md` 2026-12-23.
