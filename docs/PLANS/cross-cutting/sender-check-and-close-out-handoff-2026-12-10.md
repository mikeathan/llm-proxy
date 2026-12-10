---
status: partial
date: 2026-12-10
last_reviewed: 2026-12-10
related_specs: [SPEC-009, SPEC-003]
constitution_references: [I.4]
related_plans: [../autonomy/cross-channel-conversations-and-remote-approvals.md, improvements-2026-12-10.md, service-review-backlog.md]
evidence: Written 2026-12-10 after #420 (v0.199.2) merged and deployed. Everything below is uncommitted on `main` at `9639a951`; checks listed under Gates.
---

# Sender check and close-out: handoff

## Branch and commit state

Nothing is committed or branched (git is the owner's). The working tree on `main` holds two bundles; split them by file if two PRs are wanted:

- **Bundle 2 (code, v0.200.0):** `backend/internal/transport/http/handlers/webhook_handlers.go` (+ `_test.go`: `fromOwnerChat`, `acceptedConnector` split
  out of `ServeHTTP` to stay under complexity 12), `backend/internal/core/assistant/agent.go` (two stale "60s" comments), `docs/SPECS/communication.md` (1.12),
  `docs/api-reference.md`, `docs/learnings/communication.md`, the cross-channel plan (Phase 0 built, tunnel facts), `VERSION`.
- **Bundle 1 (close-out):** ADR-0130 and ADR-0131 `accepted` (+ `docs/decisions/README.md`), the upkeep handoff deleted, rows and Remaining Work in
  `docs/PLANS/README.md`, `improvements-2026-12-10.md`, `service-review-backlog.md`, both subsystem hubs; #422 applied locally
  (`golang.org/x/sys` 0.51.0 in `backend`, `stacks/radio`, `stacks/reminders`, tidied).
- Shared hunks: `docs/PLANS/README.md` (rows of both) and `VERSION`.

## First check after deploy (blocks trust in the sender check)

The check drops every message whose chat is not exactly the connector's `chat_id`. If the owner talks to the bot from a DM while `chat_id` is a group,
a channel or has stray whitespace, inbound stops and outbound still works. **Not checked against vertex:** the read of the deployed data was refused in this session.
Before merging, or right after deploy: send the bot one message and look for no `webhook: message from a chat that is not the connector's chat_id was dropped`
in the log; if it appears, `from_chat_id` is the value to put in Settings → the Telegram connector's Chat ID. Past `wb_telegram_<chat>_<time>` sessions in
Activity show which chat the owner really uses.

## Gates

Run: `go build ./...`, `go test ./...` (no failures), `go run ./tools/check-complexity/` (no new violations), `go test -race` on the handlers package, stacks built, vetted and
tested, `./scripts/check-agent-harness.sh` (pass, before the last doc edits: rerun). Not run: frontend gates (nothing in the frontend changed), any CI job.

## Left

- Owner: #421 (setup-node 7), #423 (checkout 7) and grouping `github-actions` in `dependabot.yml`: CI changes, not touched. Close #422 after this merges; #415 per `improvements-2026-12-10.md`.
- Owner: whether `VERSION` is `0.200.0` (a security behaviour change) or a patch; the SPEC, plan and learnings say v0.200.0.
- Cross-channel Phase 1 onward (linked channels, continuity, remote approvals) needs D1 to D4.
- The follow-up plan for reaching the service outside the LAN (Tailscale or a tunnel): start from the facts in the cross-channel plan's Remaining Work.

First file to open: `backend/internal/transport/http/handlers/webhook_handlers.go` (`fromOwnerChat`).
