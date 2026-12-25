---
status: partial
date: 2026-12-19
last_reviewed: 2026-12-19
related_specs: [SPEC-003, SPEC-006, SPEC-008, SPEC-015]
constitution_references: [I.5, II.3, III.6, V.2, IV.8]
related_plans: [panels-rung3-scripted-source.md, feature-builder-plugins.md, feature-builder-rungs-1-2-handoff-2026-12-18.md]
evidence: Built and gated 2026-12-18 on branch feature/rung3-scripted-sources (PR opened 2026-12-19). Backend, stack modules and frontend tests, complexity and harness pass; the root checks and a live build were not run.
---

# Rung 3 (scripted sources): handoff for the session after the merge

## State
- **Branch / PR:** `feature/rung3-scripted-sources`, one commit, PR to `main`. Merge before anything below. After the merge, restart from `main`.
- **Built:** runner `platform/scriptrun` (`NoProc`, pitfall 97); `core/scriptsource`; `core/scriptbuild` (async, one at a time, preemptible local lane job); the `Script` port with `Run/StartBuild/Build/CancelBuild/TakeBuild` (`stacks/sdk`, `core/stackport/script.go`, builder in `app/stack_model.go` on the owner's assistant model); stack side `stacks/agents/scripts.go` (`propose_script_source`, panel-only `script_<id>` tools, routes under `/admin/api/scripts`); chat card `ScriptDraftCard.vue` + `useScriptDrafts.ts` + `scriptsService.ts`; capabilities item `scriptItem`; Panels-page list `SavedScripts.vue`; ADR-0152 (proposed); D0 audits for Qwen3.6 (8000 and 12000 tokens) and LFM2.5.
- **Checks run:** backend `go test ./...`; `-race` on scriptbuild, scriptsource, stackport, scriptrun, capabilities; `GOWORK=off go test ./...` in `stacks/sdk` and `stacks/agents`; `check-complexity` (no new); harness check; frontend `npm test` (4824), `npm run build`, `npm run test:visual` (671 passed; `activity.visual` mobile fails on a filter-row layout shift, `assistant-canvas-touch` mobile flaked once; neither renders anything changed here, not confirmed on a clean tree).
- **Not run:** `sudo scripts/check-sandbox-under-unit.sh`; the privileged helper tests; one real scripted run under the actual unit; any live build through the card.

## Do first (in order)
1. **Owner, as root:** `sudo scripts/check-sandbox-under-unit.sh` and the privileged-helper tests. **Do not deploy the merged build before these plus one real scripted run under the unit.**
2. **Found on the first deploy (2026-12-19):** the Build menu's script examples named an MCP server (nodeherder) and did not say "script", so two runs never reached `propose_script_source`; fixed in the capabilities examples (see `docs/learnings/automation.md`, 2026-12-19). Redeploy, then retry from the menu with an HTTP source. Also fixed: a refusal for a non-HTTP source now lists the sources that work, and LFM and Mistral raw tool-call text is no longer accepted as a loop-stop answer.
   Original step: Deploy, then one real build through the card: Qwen3.6 (production model), then LFM2.5. Check: progress and Stop, a reload mid-build, Add, then ask for a panel that reads `script_<id>` and look at it. Read the deployed service with the `curl` form of `docs/guides/agent-access-to-the-running-service.md` (in an interactive zsh, where the token is set) and never print the token. Loading LFM evicts Qwen for about 36 minutes.
3. Check the two visual failures on a clean `main` (`cd frontend && npx playwright test e2e/activity.visual.spec.ts --project=mobile --trace off`); if they fail there, they are not this work.
4. Owner decisions: accept or change ADR-0152 (item 5: save is **not** step-up, because ADR-0150 pins step-up to routes that call tools; item on the builder: the assistant model builds, R2b).

## Added 2026-12-19 (branch `feature/capability-tool-hint`, ADR-0153)
- The deployed menu line still did not reach `propose_script_source` on LFM2.5 (the active primary, not Qwen3.6): see `docs/learnings/automation.md`, last entry. The branch sends the picked line's tool as `tool_hint` and adds a one-message note. **Live re-run on LFM2.5 is still to do** after deploy: pick the script line, expect a build card, then Add. If it still writes a file, the next step is to offer only the hinted tool with `required` for that turn (needs the owner).

## Left to build
- A "Use in a panel" button on the card (today it says to ask the assistant); the dry-run result is JSON text, not drawn in its piece kind.
- ~~Disable and edit for scripts; a change-ledger entry and Undo~~ Done 2026-12-20 (switch off/on, rename, ledger + Undo; ADR-0152 item 5). Replacing a script's code in place (a rebuild that keeps the id) is built too, from the card: see the script-card handoff.
- A Models-page builder role (R2); the looser-wording D0 run.
- Rung 4 (interactive widgets) stays not approved.

## Also open
- The no-match run (`conv_20261219072913`) ended at the step cap: one prompt sentence was added (`general.md` UNSURE), not measured. Loop-level fallback is described in `docs/learnings/automation.md` (2026-12-19, last entry).

## Traps
- A local model needs a window of at least 16k for dynamic tools; the build asks for a 12000-token reply and refuses a cut-off one.
- Script input is the source's decoded `Reading.Body`, never `CardText()`.
- Route count and pinned tool lists are tests in `stacks/agents/agents_test.go`; each new route changes the count. The Agents stack and SDK are their own modules: `GOWORK=off go test ./...`.
- `ScriptRequest` and `ScriptBuildRequest` are pinned to their fields on purpose.
- Git is read-only for agents here: the owner approves each commit/push. Include `backend/internal/transport/http/frontend_dist/index.html` after a frontend build.

## First files to open
`docs/decisions/ADR-0152-scripted-sources-run-as-jailed-children-and-draw-nothing.md`, `docs/PLANS/cross-cutting/panels-rung3-scripted-source.md`, `stacks/agents/scripts.go`, `backend/internal/core/scriptbuild/build.go`.
