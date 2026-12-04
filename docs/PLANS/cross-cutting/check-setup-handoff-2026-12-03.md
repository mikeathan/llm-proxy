---
status: partial
date: 2026-12-03
last_reviewed: 2026-12-04
related_specs: [SPEC-008, SPEC-003]
constitution_references: [I.1, II.3]
related_plans: [feature-builder-tier-a-handoff-2026-12-02.md]
evidence: vertex conv_20261203193409 (list all films, cut answer) and the Garden humidity card error (2026-12-03); docs/learnings/mcp.md 2026-12-03; ADR-0102, ADR-0103, ADR-0104, ADR-0105.
---

# check_setup, the cut-list fix and kept panel readings (handoff)

Replaces the handoff for PR #362 (merged 2026-12-03). Closed 2026-12-04: the code work is done; only owner checks are left.

## Branch and commit state
v0.163.0 to v0.164.1 (#363 to #366 and the sample-of-five PR) are **merged and deployed** (owner, 2026-12-04). Nothing is unpushed. This session changed only docs (this file, `docs/learnings/mcp.md`,
ADR-0107), uncommitted.

## Vertex checks (2026-12-04, API-driven, workspace-1, Qwen3.6 served at 16,384)
- **Passed:** (a) "list all films on jellyfin": 99 films, 5 real titles, card drafted, nothing from memory (v0.164.1 sample of five works); (d) "what can you do?" answers by area; (f) "add a garden humidity
  card" ends in a card (first `propose_panel` named the server, `check_setup` fixed it); (g) a terminal `curl` to Jellyfin is refused naming `source__jellyfin`.
- **Measured (ADR-0107 amendment):** a bare "hi" is 10,004 prompt tokens, 61% of 16,384, ~8.8k of it tools; a 6-step run reached ~14.6k a step. Decision: leave the tool list; per-profile sets and
  on-demand schemas were weighed and not built (docs/learnings/mcp.md 2026-12-04).
- **Not run:** the second model (deepseek-v4.1-flash); (c), (e), (e2), (e3) and the "Make movies fit the chat" chip need the browser (the UI will not sign in with an admin token) and step-up edits.
  The component tests cover them (`npm test`, 3,995 tests); the live check is a smoke only.
- Driving a chat from the API: POST `/admin/api/conversation/message` `{workspace_id, conversation_id, message}`, then poll `GET /admin/api/conversation/sessions/workspace-1/<id>` (`history`;
  `run.prompt_tokens` is on the user message). One chat at a time per workspace. `LLM_PROXY_TOKEN` is an admin token; `/admin/api/sources/test` is step-up.

## Built, and the checks run
- **Earlier (merged):** `check_setup` (ADR-0105), cut-list notes with `pick_examples` (ADR-0102), kept panel readings, draft at once (ADR-0106), source rows.
- **Cut read step (ADR-0106 amendment):** no model drafted after a cut answer on vertex, so a cut read gets a fixed next step ("Make movies fit the chat"): `ServicePart.Cut`
  → `models.StepService.Cut` → `nextsteps/cutreads.go`. **Real paths after a panel path miss:** `stacks/agents/pick/similar.go`, `panels.Failure.Paths`.
- **Divide (ADR-0108, SPEC-008 2.11):** `sources.Field.Divide`, applied in `pickValue` and the rows; `propose_source` takes it; the source form has "Divide by". `propose_source`'s
  description now has a bound test beside the schema one.
- **Fix with the assistant (ADR-0108):** inside a failing panel card's Settings, on an HTTP source row after its test fails, and as "Ask the assistant" on a stopped MCP server card (no tool changes a server); `useAskPanel.ask` → `AskPanel` → `AssistantChat.useText`; prefills, never sends.
- **Grouped `capabilities` (ADR-0107):** overview by area, `area=<id>`, `area=tools`; cut to the tools the chat is shown. On-demand tool schemas were deferred with numbers (22,501
  characters for 30 core tools; the 8K window offers 15 = 8,717).
- Run: backend `go build ./...`, `go test ./...` (all ok), `go run ./tools/check-complexity/` (no new violation); `GOWORK=off go vet ./... && GOWORK=off go test ./...` in
  `stacks/agents`; `npm test` (3,995 tests), `npm run build` (vue-tsc + lint), `npm run test:visual` (532 passed, 5 failed: storage, weather, newsroom specs, none in panels,
  sources or the dashboard; not compared with a pristine tree this time, git being read-only); `./scripts/check-agent-harness.sh` (pass). **Not run:** anything of v0.164.0 beyond the three API checks above; the 5-item sample on vertex.
  `gofmt -l` lists `internal/app/draft_offers_test.go` and `internal/core/assistant/request_size_test.go`, which this work did not touch.

## Left, in order (all owner)
1. Before step 2, while `movies` is still cut: ask "list all films on jellyfin" in a fresh chat and look for the card or the chip "Make movies fit the chat" (chips are SSE, not in the API history).
2. Edit the `movies` read (step-up): pick `Items[*].Name`, `Items[*].ProductionYear`, `TotalRecordCount`; drop `Fields=PrimaryImage,MediaSources`; set Runtime unit `min` and Divide by `600000000`, then test
   the read: 95.7, not 57428160000 (check c).
3. Set the garden panel's `time_scope` to `last_24_hours` (vertex has no saved panel now).
4. Optional smoke checks only if a screen misbehaves: (e) Fix with the assistant in a failing panel card, (e2) Fix under a failed source test, (e3) Ask the assistant on a stopped MCP server.
5. Reopen the tool-list question only if a run on vertex hits the context limit; re-measure with `run.prompt_tokens`.

## Traps found
- `stacksdk.WithResultChars(ctx, 0)` sets nothing and does not clear a cap: pass the limit explicitly (`callTool`).
- The core lists tools on every step of a run: nothing that changes during a chat may be in a tool description.
- `ListTools` must never wait: `panelViews.peek` uses `TryLock`, so a panel being refreshed reads as "not read yet".
- A source read's outcome is keyed by its cache key: an edit starts clean; only a chat's own call may set or clear needs_picks.
- `toolregistry.cleanParts` rebuilds each `ServicePart`, and `Normalize` and the frontend `readsOf` rebuild each `Field`: a new field must be copied in each or it never arrives.
- `stacks/agents` is not in `go.work`: build and test it with `GOWORK=off`.
- The 8K first-request test and the 1,024-byte tool description bound fail silently in use; both have tests. Models ignore a rule sentence at the end of a tool note when the rows look like an answer: make the step fixed.

## First thing to open
`backend/internal/core/nextsteps/cutreads.go`, then `backend/internal/core/capabilities/overview.go`.
