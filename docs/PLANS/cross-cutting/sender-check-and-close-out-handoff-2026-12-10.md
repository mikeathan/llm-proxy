---
status: partial
date: 2026-12-10
last_reviewed: 2026-12-10
related_specs: [SPEC-009, SPEC-003]
constitution_references: [I.4]
related_plans: [../autonomy/cross-channel-conversations-and-remote-approvals.md, outside-the-lan-access.md, improvements-2026-12-10.md, service-review-backlog.md]
evidence: Rewritten 2026-12-10 after #424 (v0.200.0, sender check) and #425 (v0.200.1) merged and deployed. The uncommitted changes are v0.200.2 to v0.203.0 (below).
---

# Sender check and close-out: handoff

## Branch and commit state

On `main` at `da50aca3`, **uncommitted and unpushed** (git is the owner's). Two bundles, split by file if two PRs are wanted:
**v0.201.0** (cross-channel Phase 2 first slice, per chat, plus the Settings field: `CommunicationSettings.vue`, `types/admin.ts`, its test, the rebuilt `frontend_dist/index.html`; `handlers/webhook_threads.go` + `webhook_threads_test.go`, `webhook_handlers.go` (`threads`, `inbound.continuity`, `/new`), SPEC-009 1.14, learnings, the plan's Phase 2 note) and **v0.200.2**, the secret checked before the per-connector rate
limit (`handlers/webhook_handlers.go` `acceptedConnector`, its test, SPEC-009 1.13, `api-reference.md`, `learnings/communication.md`),
the new plan `outside-the-lan-access.md` (+ its README row and the communication hub link), this handoff, `VERSION`.

## Checks

v0.201.0 adds: `go test -race` on the handlers package (pass), frontend `npm test` (4357 passed), `npm run build`, `npm run test:visual` (597 passed, 37 skipped).
Design review (advisor) rejected one thread per workspace; it is per chat (see `learnings/communication.md`). Two-turn history is now pinned by `TestAssistant_ARepeatedConversationIDContinuesTheHistory` (a characterisation test). A second message sent while a turn runs cancels it (existing behaviour).

Run: `go build ./...`, `go vet ./internal/transport/...`, `go test ./...` (no failures), `go run ./tools/check-complexity/` (OK, no new
violations), `./scripts/check-agent-harness.sh` (pass). Red first: `TestWebhookHandler_CallsWithoutTheSecretDoNotSpendTheRateLimit`
failed with 429 on the stranger's second call, passes after. **Not run:** CI.

## v0.202.0 and v0.203.0 (built, uncommitted)

- **v0.202.0, group chats** (SPEC-009 1.15): `owner_user_id`; a group `chat_id` without it receives nothing. Settings has the field.
- **v0.203.0, remote approvals** (SPEC-009 1.16, SPEC-006 1.14): `internal/core/remoteapprovals` (new), `eventbus.AddTap`, `assistant.ResolveGuardrailDecision`
  (the web handler uses it too), `tools.InteractiveSender` + Telegram `SendWithActions` / `UpdateMessage` / `AnswerCallback`, the webhook's `callback_query` branch,
  `app/remote_approvals.go` (wiring), a Settings toggle. Checks run: `go test ./...`, `-race` on remoteapprovals, eventbus, assistant, handlers, notifiers; complexity OK;
  `npm test` 4363, `npm run build`. **Not run:** the full visual suite after the toggle was added, CI, anything against real Telegram.
- **Live check, in order:** (1) Settings → Communication → edit the Telegram connector → turn on "Approve blocked tool calls from this chat" (needs the workspace and the
  webhook registered; in a group also Owner user ID) and save; (2) make the agent do something a guardrail blocks (e.g. a terminal command not yet allowed) from a
  chat, and look for the message with three buttons within a second; (3) press Approve once: the run continues, the message says "Approved once ✓" and the web
  prompt clears; (4) block again and answer in the web UI: the phone message says "Answered in the web UI."; (5) block, wait over 5 minutes: it says "Timed out";
  (6) restart the service with a question open and press: "No longer waiting". If no message arrives, look in the log for `remote approvals:`.
- **Known limits:** the wait is still 5 minutes (D3 not built); the pending table is in memory; Telegram only; a send is not skipped while the web UI is open.

## After deploy: check the new behaviour (v0.201.0)

Continuity is **off** until a connector has a value in Settings → Communication → "Keep one conversation going for (hours)" (try `6`). Off, nothing
changes except that `/new` now answers "Starting a new conversation." With it on: send two messages a minute apart (one conversation in
Activity), then `/new` and a third (a second one). Before turning it on for a model that re-emitted old answers, replay that case (D2).

## Decisions and ideas from the design review (2026-12-10), none built

- **Group chats: built (v0.202.0).** The sender check compared only the chat, so a group as `chat_id` let every member run the agent. Now `owner_user_id` is required for a negative chat ID (SPEC-009 1.15). A group already in use stops receiving until Owner user ID is set.
- **Continuity survives a restart:** on a miss, look up the newest stored `wb_<type>_<chat>_*` session in the window instead of the in-memory map (check persistence can list sessions by update time cheaply).
- **Overlapping messages:** `chat.Service.Run` keeps one turn per workspace, so a Telegram message also cancels the owner's running web chat. Queueing connector turns behind it changes that service's contract: propose, do not build.
- **Telegram command menu:** register `/new`, `/remind`, `/research`, `/run` with `setMyCommands` when the webhook is registered (nothing calls it today).
- **Continuity on by default:** needs the recorded small-model re-emission case replayed (D2); look in the testdata for the recording first.
- **Phase 3, approve guardrail blocks from the phone:** the most valuable new feature here; it does not need Phase 1 (the configured chat is the one allowed sender). Plan it with `task-planning` first. Traps: a button press parses as chat 0 and is dropped today; the 1-per-second limit would `429` a press after a message; `answerCallbackQuery` must be quick; an approval wait must not hold the GPU lane.

## Left, in order (owner)

1. **Telegram sender check on vertex** (v0.200.0, never checked live): send the bot one message; if the log shows `webhook: message dropped, it is not
   from the connector's chat_id (and owner_user_id, which a group needs)`, put its `from_chat_id` in Settings → the connector's Chat ID, and, **if the Chat ID is a group
   (negative), its `from_user_id` in Owner user ID**: since v0.202.0 a group connector without Owner user ID receives nothing.
2. **MCP live check** (Agents → Tools): mcp-go v1 refuses a redirect or SSE endpoint on another origin.
3. **Restart backend** on vertex once (`journalctl -u llm-proxy` shows "Shutting down application..."; no orphan `llama-server`), the unit
   check (`systemctl show llm-proxy -p WatchdogUSec -p Type` → `60s` / `notify`), and the backup restore (`service-review-backlog.md`).
4. **Decide:** O1 and O2 in `outside-the-lan-access.md`.
5. **Decide (CI change, not made):** Dependabot's Go group PRs fail `go: updates to go.mod needed; go mod tidy` across the eight modules.
   Options: a workflow that runs `go mod tidy` and pushes to the bot's branch (needs write permission on bot branches), or tidy by hand
   per PR (as done for #412). Also optional: the richer-data 390 px pass for Models, Network, Radio, Agents, Settings, Activity; which
   October proposed plans to close.

First file to open: `docs/PLANS/cross-cutting/outside-the-lan-access.md`.

## Tunnel support (v0.204.0) — what is left for the owner

Built and tested (unit/component): address validation, error codes, in-page tunnel guide, `docs/guides/webhook-tunnels.md`, ADR-0133 (proposed),
`allowed_updates` now includes `callback_query`. **Not run over real HTTPS**: neither `cloudflared` nor `tailscale` was installed where it was built.

Live check once vertex has https (follow the guide): set up one tunnel → Register → Verify shows Live; send a message from the owner chat;
a call with a wrong secret gets 401; `/admin/` through the tunnel host answers 421; stop the tunnel / use a wrong port and confirm the panel's
explanation reads right; confirm Tailscale's `--set-path` forwards the path as the guide's command assumes (version-dependent, unverified).
Existing webhooks pick up `callback_query` at the next startup re-registration.

## Webhook upkeep (v0.205.0)

Built: a route test pinning what a tunnel check sees, startup/Register refusal of an unusable address, the Telegram command menu set on Register, per-connector
status on the Exposure card (local facts only), the `govulncheck` "could not run" summary. Live check adds: Register again and look at the bot's `/` menu; the Exposure
card shows the last message time after one arrives.
Reported, not built (need you): a second inbound connector (a new dependency, network access and secrets; email only sends today), linked channels (design note
in the cross-channel plan, Phase 1), sharding the visual suite (it is not in CI; locally about 2.2 minutes, so little to win).
