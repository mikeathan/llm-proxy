---
status: partial
date: 2026-12-12
last_reviewed: 2026-12-12
related_specs: [SPEC-007, SPEC-009]
related_plans: [attention-policy, chat-to-automation, memory-consolidation]
evidence: Branch claude/phone-keyboard-and-open-items-1212; checks listed below were run 2026-12-12.
---

# Phone, keyboard and open items: handoff

**Status: partial.** Branch `claude/phone-keyboard-and-open-items-1212`, commits on `main`, see below. Pushed; the PR is opened from it.

## Built and checked
Backend `go build`, `go test ./...`, `check-complexity`; frontend `npm test` (4456), `npm run build`, `npm run test:visual` (after the event-trigger slice, not re-run after the attention glance, which changes no visual baseline); `check-agent-harness.sh`.

## Built on the branch (six commits)
Phone and keyboard pass; event triggers (ADR-0139, SPEC-007 1.30); attention glance `quiet_until` (SPEC-009 1.25); **Chat to Automation** first form (trace, least-privilege defaults, `POST …/automation-draft`, Automate button; SPEC-007 1.31); **presence routing** (ADR-0140, SPEC-009 1.26, `presence_minutes`, off by default); this handoff.

## Left, in order (none is startable without a decision or a design)
1. **Memory consolidation** (`../memory/memory-consolidation.md`): sized L (proposal store, hygiene rules, two model passes with record-replay tests, a lane-admitted endpoint) and its Phase 4 review inbox is gated on `../autonomy/autonomy-ux-design.md` Phase 2. `MemoryReviewDialog` is the existing accept/reject surface to reuse. Not started in this branch; extraction stays off the run path and only proposes (ADR-0005); the Dream sweep waits ~30 days (ADR-0121).
2. **Telegram channels as brief sources:** the newsroom handoff lists it under "Parked by the owner (future work)" (`../autonomy/newsroom-handoff-2026-11-25.md`, item 2, with the shared slot keyed by channel in `stacks/newsroom/brief/types.go`). The mechanism is not designed (the bot as a channel admin, or the public `t.me/s/<channel>` page); channel text is untrusted and must cross the stack boundary through a typed `stacksdk` port (add the type to `PortTypes()`, mind the `editionJoining` field-copy trap, run stack tests with `GOWORK=off`).
3. **Chat to Automation, rest:** D2 (disable the button for a failed chat, with the reason), the file-trigger suggestion, `internet_only` for public-only hosts, the "standing goal instead" offer, a record-replay test, a live check.
4. **2D scene mode** for the 3D canvas: `../assistant-ui/scene-topics-on-demand.md` records "no 2D mode" with no design and no request; it is a second renderer, so it needs a design first. The real-phone bloom check is the owner's.
5. Dependabot Go `go mod tidy` failure: a CI change, ask first.

**Descoped:** held notices as a brief section — the 08:00 digest and Settings -> Attention already deliver them, and a brief section would carry watcher text across the stack boundary.

## Owner checks
Presence routing: set Settings -> Attention -> "Reply where you wrote last" to 30, write from Telegram, trigger a notice, see it arrive only there. Chat to Automation: open a chat that used tools, tap Automate, check the form's task, tools and network. Event triggers live (a real inbox folder and a watched page); held list after the 08:00 digest; the vertex checks in `post-deploy-checks-handoff-2026-12-12.md`.

## First file to open
`../autonomy/attention-policy.md` (item 1), then `../automation/chat-to-automation.md`.
