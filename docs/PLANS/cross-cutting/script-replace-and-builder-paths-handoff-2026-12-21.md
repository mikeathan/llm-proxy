---
status: partial
date: 2026-12-21
last_reviewed: 2026-12-21
related_specs: [SPEC-008]
related_plans: [cross-cutting/mcp-script-builds-and-tool-room.md]
evidence: conv_20261221202410 (vertex); docs/learnings/mcp.md 2026-12-21 entry "A replace on a full list…"; checks below were run 2026-12-21.
---

# Script replace without a panel, and where a script's values are: handoff

**Status: partial. All the code is built; only the live check is left.** The changes are uncommitted on `main` (base `16123da4`); the main session
opens the pull request after review. Merge order does not matter.

## Built

- **Card** (`frontend/src/components/AgentIde/assistant/ScriptDraftCard.vue`): after a replace, a forced replace, a 404 found to be this build's
  replace, and a reloaded replaced card, the card reads the panels.
  - A panel draws the script: the old copy and "Open Panels".
  - None does: "No panel shows it yet" and "Add panel to dashboard" (`addPanel`, the panel step only).
  - The panels cannot be read: no claim.
  - A full list names the script the build replaces.
- **Builder note** (`stacks/agents/script_calls.go` `callsHint`, `scripts.go` `readHint`, `pick.Path.Subscripts`): each value is told from the top of
  the input as Python subscripts. The core's hint cap is 2,048 bytes.
- **Dry-run dependence check** (`backend/internal/core/scriptbuild/depends.go`, `ScriptBuildRequest.Fields`, owner's yes 2026-12-21): one re-ask when
  the answer repeats an undeclared value of a call's answer and ignores a declared field; the second script is kept, or the first if the second
  fails. ADR-0156 amendment, SPEC-008 2.37.

## Left

1. **Owner: try it live after deploy.** Repeat the request of `conv_20261221202410` on vertex.
   - Expect the first script to read `water_leak` at its place, or a second try whose log line reads "The test failed, so the model is rewriting it".
   - The journal trace `script build dry run` shows the outcome "The script's answer did not change with …".
   - Then replace a script that has no panel, and confirm the card offers "Add panel to dashboard".

## Traps

- The panel step after a replace must not go through `add()`: the target is still set in that session.
- The dependence check compares outputs only after both inputs went through the same decode and re-marshal: Go writes map keys sorted.
- `ScriptBuildRequest` is pinned by `TestScriptBuildRequest_HasNoWayToChooseHowItIsBuilt`: a further field needs the owner's yes again.

## First thing to open

The vertex chat, then `journalctl -u llm-proxy | grep "script build"` for the dry-run trace.
