---
id: ADR-0153
title: A capabilities-menu line for a draft tool tells the model its tool in a one-message note
status: proposed
date: 2026-12-19
subsystems: [admin-ui, automation]
supersedes:
superseded_by:
---

# ADR-0153: A capabilities-menu line for a draft tool tells the model its tool in a one-message note

## Context
The Build menu's script lines already name an HTTP source and start "Build a script that…" (ADR-0152). On 2026-12-19 a picked line ("Build a script that ranks the 5 largest items in jellyfin and shows them as a list", `conv_20261219082536`, LFM2.5-24B-A2B, 49152-token budget, so not a small-window trim) still ended in `write_file`: the model wrote `jellyfin_top5_largest.py` with invented sample output and never called `propose_script_source`. The menu knew the line's tool (`Item.Tool`); the composer sent only the sentence.

## Decision
1. **The picked line's tool rides with the message.** `CapabilityItems` emits `(text, tool)` for a line whose tool starts `propose_` (the drafts; a read or lookup needs no nudge). `AssistantChat` keeps the pair until the one send and sends `tool_hint` only while the box still holds the picked sentence; an edited, replaced, queued or restored message goes without it.
2. **A note, not a forced call.** `chat.Request.ToolHint` becomes `prompts.ToolHintNote(tool)`, appended to the model's copy of the last user message like the helpers and scene notes (ADR-0129): never stored, never in the system head (KV cache kept), ignored by recall (`ContextNotePrefix`).
3. **Client input is never trusted to add a tool.** The name must match `^[a-z][a-z0-9_]{0,63}$` and be shown to this run (`toolHintFor` asks the built agent, `Agent.Offers`: after guardrails, the profile, `exclude_tools` and the small-window trim, which drops a stack tool on a 21848-token local window while the menu still lists it); otherwise the message runs as typed, and the drop is logged. The note says to call the tool once and reply when it answers (a second build while one runs is refused with `ErrBusy`). Approval and guardrails are untouched.
4. **Rejected:** a named `tool_choice` (`models.ToolChoice` has auto, required, none only, and a named form on a local server's tool format is untested); blocking `write_file` (changes every chat); more menu wording (the third failure of that approach).

## Consequences
If a live run on the menu line still writes a file with the note present, the next step is to offer only the hinted tool with `required` for that first turn; that changes the agent loop and needs the owner.
