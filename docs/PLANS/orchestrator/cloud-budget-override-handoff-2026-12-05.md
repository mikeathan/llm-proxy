---
status: partial
date: 2026-12-05
last_reviewed: 2026-12-05
related_specs: [SPEC-005, SPEC-001]
constitution_references: []
related_plans: []
evidence: vertex 2026-12-05, conversation conv_20261205084737 (workspace-1) failed on deepseek-v4.1-flash, a new chat worked. DEBUG "ListModels returning" lines showed context_budget 30000 for four cloud models while the startup sync lines said 991808 / 1040384. Learnings entry docs/learnings/orchestrator.md (2026-12-05); SPEC-005 1.9, SPEC-001 1.19.
---

# Cloud budget override: what is left (handoff, v0.171.1)

**Merged (checked 2026-12-09):** v0.171.1 in #375 (`51c96745`). What is left is item 1, the owner's healing of the four saved overrides on vertex.

## Branch and commit state
- **Update 2026-12-07:** merged as #375 (v0.171.1). Items 1 and 2 below are done: vertex's `settings.yml` holds no `context_budget` override, and `Hold` no longer appends a repeat of an unanswered message (v0.183.1, ledger `orchestrator.md` 2026-12-07). The text below is the 2026-12-05 state.
- Branch `fix-cloud-budget-override`, cut from `origin/main` at 880bcc7e (v0.171.0, #374 merged).
- No frontend change, so no `index.html` to rebuild.

## Built (uncommitted)
1. **Root cause:** the add handler no longer saves the form's pre-filled tier defaults as `model_overrides`. `explicitTuningOnAdd` (`model_handlers.go`) treats `max_tokens`, `context_budget` and `max_steps` equal to `assistant.ProviderTiers()[provider]` (the table the form reads: `admin_handlers.go` `convertProviderTiers`) as the form's own, not an override. `max_steps` stays on the model (a 0 there would fall back to `DefaultMaxSteps` 25, not the tier) and is only left out of the override write. Add path only. Tests: `model_add_budget_test.go`, `TestExplicitTuningOnAdd`.
2. **Sieve:** `ContextSieveWarning` is sent only once the run has a ledger (progress) and says "history budget reached" (`sieve.go` `prune`). Warnings are matched by the owned prefix `ContextSieveWarningPrefix`, since old-wording copies can sit in stored conversations (`TestSieveWarning_OldWordingStillRecognised`). Tests: `TestAgent_SieveNoWarningBeforeTheRunHasProgressed` and the updated sieve tests.

## Left, in order

### 1. Heal the four overrides already saved on vertex (owner action; not done through the API)
`deepseek-v4.1-flash`, `beam-contributor`, `hy4-flash` and `nemotron-3.5-super-vl:free` keep `context_budget: 30000` in `settings.yml`; nothing migrates them (no legacy shims). In Models, edit each and type its derived value in **Context budget (chars)**: deepseek-v4.1-flash **991808**, nemotron-3.5-super-vl:free **991808**, beam-contributor **1040384**, hy4-flash **1040384** (use the number the DEBUG line shows if a catalog refresh changed it). A value equal to the derived one is not saved as an override. Trap: the form is pre-filled with the current 30000, so saving untouched keeps it.
- Verify with log level DEBUG: `ListModels returning | model <name> ... context_budget N` shows the derived value (the startup `Sync: model metadata applied` lines run before overrides and do not). Then re-send "Make a dashboard panel from my nodeherder MCP server." in `conv_20261205084737`.
- Vertex's log level was set to DEBUG on 2026-12-05 08:58; a log-level change restarts the local model (audit B2). Set it back to INFO when done.

### 2. ~~Repeated user message after a failed turn~~ — fixed in v0.183.1 (#389): `Hold` keeps the trailing unanswered copy when the text is the same. The note below is the original analysis.
**Cause not verified.** Candidates: `Hold` (`core/chat/conversation_service.go`, `Hold`) appends the message before the turn runs, and `initSession` skips its own append only when the stored last message equals it; a resend after a turn that ended with no assistant message appends another identical copy (3 in `conv_20261205084737`). Not fixed: the fix is a product choice (drop a trailing unanswered duplicate, or remove the message when the turn fails) and needs a decision, plus a test in `core/chat`.

## Checks
Run in the last session: `go build ./...`, `go test ./...`, `go run ./tools/check-complexity/`, `./scripts/check-agent-harness.sh` (results in the final message). Not run: frontend suites (no frontend change); anything on vertex.

## First file
`docs/PLANS/orchestrator/cloud-budget-override-handoff-2026-12-05.md` item 1, then `backend/internal/core/chat/conversation_service.go:326`.
