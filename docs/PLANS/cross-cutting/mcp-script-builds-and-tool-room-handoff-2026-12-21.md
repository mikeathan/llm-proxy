---
status: partial
date: 2026-12-21
last_reviewed: 2026-12-21
related_specs: [SPEC-001, SPEC-008]
related_plans: [mcp-script-builds-and-tool-room, job-run-tool-room-fit]
---

# Handoff: script builds over MCP and the tool room (2026-12-21, evening)

- **Branch / state:** `script-answers-named-and-tool-room`, from `main` 794ea3f1, committed, not pushed, not deployed.
- **Built on it:** a script names its values and its card shows the panel (ADR-0152); the chat's own model builds; tight stubs, the cloud window and one-step
  overflow recovery on every provider (ADR-0155); one wrong letter in a server's name (ADR-0157); the tool-room eval and the tool size budgets.
- **Checks run:** backend build, tests, complexity; stacks/agents tests; harness check; frontend tests, build and the scripts visual spec (first commit). **Not run:**
  any live run of this code.
- **Left, in order:**
  1. Owner deploys. Run the same `/script` sentence on the 16k model. Expect in the journal: `decision deferred … still_over false … tightened` above 0, and
     `script build asks the model` naming the chat's model with no model load between the chat and the build.
  2. The saved script of `conv_20261221214235` still prints bare values: "Change it" on its card, or ask again.
  3. One cloud chat with `/script`: the build must not wait for the local lane.
  4. Accept or change ADR-0152, 0155, 0156, 0157, 0158 (all still proposed).
  5. The system message names every tool a second time (about 950 characters) and repeats rules. Shorten it only with `scripts/prompt-eval.py` before and after.
  6. The MCP guide is cut to 3,000 characters with its ~6 KB JSON first (`utils.go`): put prose before JSON, or let the guide size itself; measure first.
  7. A composition-level test over the app's real `run.ResolveOptions`; a replay of the 08:07 run.
  8. `e2e/activity.visual.spec.ts` (mobile) fails on a clean `main` too: relative times or layout, not this work.
- **Traps:** the size eval reads `stacks/agents/testdata/prompt-tools.json`; after changing a drafting tool run
  `UPDATE_GOLDEN=1 go test -run TestPromptTools .` in `stacks/agents`. A cloud window counts only when it is published, not when it is the provider tier's guess.
- **Open first:** `backend/internal/core/assistant/tool_room_eval_test.go`, `docs/PLANS/cross-cutting/mcp-script-builds-and-tool-room.md`.
