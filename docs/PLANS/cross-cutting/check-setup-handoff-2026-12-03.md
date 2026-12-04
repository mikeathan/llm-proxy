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

Replaces the handoff for PR #362 (merged 2026-12-03); its open vertex checks are carried below.

## Branch and commit state
v0.163.0 to v0.164.0 (#363 to #366) are merged and deployed (vertex build commit b8ea1ddc, which is #366; it reports its own version string v0.163.3). The branch
`cut-list-sample-of-five` (from `origin/main`), v0.164.1, PR (number in the PR description) is **pushed, not merged, not deployed**. It holds one change: a list that did not fit the chat shows at most
5 items (ADR-0102 amendment, SPEC-008 2.12). No frontend change, so no `index.html` rebuild.

## Vertex check of v0.164.0 (2026-12-04, API-driven, workspace-1, Qwen3.6)
- (d) "what can you do?": called `capabilities` with `area=tools` straight away (not the overview first); the answer was accurate and grouped. Pass, in part.
- (a) "list all films on jellyfin": `source__jellyfin` returned "27 of 99 items of rows"; the model called `propose_source` itself (card made, so the fixed chip is not expected) and then wrote a
  26-row table whose titles (The Matrix, The Shawshank Redemption, Return of the King twice) cannot be in the alphabetical rows the tool returned (D to F in the visible tail). **Fail:** list written
  from memory. The session history cuts a long tool message, so the rows could not be diffed exactly. Conversation `chk_a_1796394887056`.
- (b) a system-info question: used `top_processes` and `df -h`; no cut read, so no chip. Weak check.
- Not run: (c), (e), (e2), (e3), (f), (g) (UI or owner edits). Chips are SSE events and are not in the session history: look in the browser.
- Driving a chat from the API: POST `/admin/api/conversation/message` `{workspace_id, conversation_id, message}` answers `running`; poll `GET /admin/api/conversation/sessions/workspace-1/<id>`
  (`history`). `LLM_PROXY_TOKEN` is an admin token; `/admin/api/sources/test` is step-up, so the full read cannot be seen that way.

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

## Left, in order
1. **Owner: review and merge the sample-of-five PR, then deploy v0.164.1.**
1a. **Test it first (the point of the PR):** ask "list all films on jellyfin" in a fresh chat on vertex (no side effect). Pass: the answer says 99 films, that only a sample could be read, shows at most 5
   titles (all real; compare with the Jellyfin library), and a card appears (or the chip "Make movies fit the chat" if the model did not draft). Fail: a long table or titles not in the library. If it fails, build
   the next option in ADR-0102's amendment: a fixed reply written by the core from the tool result's own count and rows. Repeat on a second model (deepseek-v4.1-flash) if one is configured.
2. **Vertex checks after deploy (from v0.164.0, still open):** (a) "list all films on jellyfin": the answer shows and a chip "Make movies fit the chat" appears; pressing it makes the model call `propose_source` and a
   card appears (no chip if the model drafted by itself); (b) `system-info` asked about (a read that fits) gives no chip; the chip follows the read that was cut, so while `movies` is cut any
   question reading it shows it; (c) edit `movies` in Agents: Runtime gets unit `min`, Divide by `600000000`, then test the read: 95.7 not 57428160000; (d) "what can you do?" calls
   `capabilities` and answers from the overview, then asks again with an area; (e3) a stopped MCP server card shows Ask the assistant; it fills the box and the assistant says what to edit, not that it fixed it; (e2) on Agents · Tools, test a source read that fails (break its path in a copy): Fix appears under the result and fills the box with the source name; (e) with a saved garden panel whose piece fails: Settings shows "Fix with the assistant", it fills the box
   with the panel id, and the assistant calls `check_setup` and offers `propose_panel` with `replaces`; (f) "add a garden humidity card" ends in a card, or the second try uses a path from
   the failure message; (g) from #362: a terminal `curl` to the Jellyfin host is refused and names `source__jellyfin`. Use test prompts with no side effect ("remind me at 5" sets a real reminder).
3. **Owner edits on vertex (step-up):** the `movies` read picks `Items[*].Name`, `Items[*].ProductionYear`, `TotalRecordCount`, drops `Fields=PrimaryImage,MediaSources`, and sets
   Divide by on Runtime (see 2c); the garden panel's `time_scope` becomes `last_24_hours`; vertex has no saved panel now.
4. **Owner decisions:** after #366 merges, measure the tool list on vertex before planning per-profile tool sets
   or on-demand schemas (ADR-0107).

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
