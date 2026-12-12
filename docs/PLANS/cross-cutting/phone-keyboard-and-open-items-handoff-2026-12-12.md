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
1. **Memory consolidation** (`../memory/memory-consolidation.md`): Phases 0 to 2 are a proposal store, hygiene rules, two model passes and a manual endpoint. They were **not** started on purpose: proposals with no review screen (Phase 4) would have no reader, which is the "a state needs a reader on every surface" trap. Build Phases 0 to 2 and 4 together; extraction stays off the run path and only proposes (ADR-0005); the Dream sweep waits ~30 days (ADR-0121).
2. **Telegram channels as brief sources:** needs the owner to choose the mechanism first: the bot as a channel admin (`channel_post` updates through the webhook) or reading the public `t.me/s/<channel>` page. Either way channel text is untrusted and must cross the stack boundary through a typed `stacksdk` port (add the type to `PortTypes()`, mind the `editionJoining` field-copy trap, run stack tests with `GOWORK=off`).
3. **Chat to Automation, rest:** D2 (disable the button for a failed chat, with the reason), the file-trigger suggestion, `internet_only` for public-only hosts, the "standing goal instead" offer, a record-replay test, a live check.
4. **2D scene mode** for the 3D canvas (nobody asked); the real-phone bloom check is the owner's.
5. Dependabot Go `go mod tidy` failure: a CI change, ask first.

**Descoped:** held notices as a brief section — the 08:00 digest and Settings -> Attention already deliver them, and a brief section would carry watcher text across the stack boundary.

## Owner checks
Presence routing: set Settings -> Attention -> "Reply where you wrote last" to 30, write from Telegram, trigger a notice, see it arrive only there. Chat to Automation: open a chat that used tools, tap Automate, check the form's task, tools and network. Event triggers live (a real inbox folder and a watched page); held list after the 08:00 digest; the vertex checks in `post-deploy-checks-handoff-2026-12-12.md`.

## First file to open
`../autonomy/attention-policy.md` (item 1), then `../automation/chat-to-automation.md`.
