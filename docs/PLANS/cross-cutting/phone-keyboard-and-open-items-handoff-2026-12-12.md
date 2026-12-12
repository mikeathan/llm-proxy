---
status: partial
date: 2026-12-12
last_reviewed: 2026-12-12
related_specs: [SPEC-007, SPEC-009]
related_plans: [attention-policy, chat-to-automation, memory-consolidation]
evidence: Branch claude/phone-keyboard-and-open-items-1212; checks listed below were run 2026-12-12.
---

# Phone, keyboard and open items: handoff

**Status: partial.** Branch `claude/phone-keyboard-and-open-items-1212`, three commits on `main` (phone and keyboard pass; event triggers `after`/`file`/`watch`, ADR-0139, SPEC-007 1.30; attention glance `quiet_until`, SPEC-009 1.25). Pushed with the PR.

## Built and checked
Backend `go build`, `go test ./...`, `check-complexity`; frontend `npm test` (4456), `npm run build`, `npm run test:visual` (after the event-trigger slice, not re-run after the attention glance, which changes no visual baseline); `check-agent-harness.sh`.

## Left, in order
1. **Presence routing** ("the channel you used last") — a product choice the owner has not made (`../autonomy/attention-policy.md` Remaining Work); needs an ADR first. Approvals keep their own path (ADR-0137).
2. **Chat to Automation** (`../automation/chat-to-automation.md`) — check Feature Builder Tier A first so a second path is not built.
3. **Memory consolidation** Phases 0 to 2 — extraction off the run path, proposals only (ADR-0005); the Dream sweep waits ~30 days (ADR-0121).
4. **Telegram channels as brief sources** — a typed `stacksdk` port; mind the `editionJoining` field-copy trap; run stack tests with `GOWORK=off`.
5. **2D scene mode** for the 3D canvas (nobody asked); the real-phone bloom check is the owner's.
6. Dependabot Go `go mod tidy` failure — a CI change, ask first.

**Descoped:** held notices as a brief section — the 08:00 digest and Settings -> Attention already deliver them, and a brief section would carry watcher text across the stack boundary.

## Owner checks
Event triggers live (a real inbox folder and a watched page); held list after the 08:00 digest; the vertex checks in `post-deploy-checks-handoff-2026-12-12.md`.

## First file to open
`../autonomy/attention-policy.md` (item 1), then `../automation/chat-to-automation.md`.
