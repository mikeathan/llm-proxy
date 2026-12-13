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

## Also built after the first push
Chat to Automation: daily via `Schedule`/`toTrigger`, a file-trigger suggestion from a folder the user named, a failed chat refused (422) with the button off and the reason. **Repeated facts** in Memory Clean-up (ADR-0141, SPEC-004 3.15): the deterministic part of consolidation; it reaches the owner through the existing archive and undo.

## Left (each has a recorded reason; none is startable without a new input)
1. **Memory consolidation, the model parts:** extraction (the per-chat Memory review already does it), an LLM merge pass, contradictions, the 03:00 schedule. ADR-0141 says why they were not built; the Dream sweep waits ~30 days (ADR-0121).
2. **Telegram channels as brief sources:** ADR-0142 chooses the public `t.me/s/<channel>` page; first step is recording one real channel page as a fixture.
3. **2D scene:** built as a Top view button (ADR-0142). The real-phone check of it and of the bloom is the owner's.
4. **Chat to Automation:** the standing-goal offer is built (2026-12-13, a Goal button, SPEC-007 1.32). Still left: `internet_only` for public-only hosts, a recorded-model test, a live check.
5. ~~Dependabot Go `go mod tidy` failure~~ done 2026-12-13: `.github/workflows/dependabot-tidy.yml` tidies a Dependabot PR and pushes (not run on GitHub yet; read its first run).

**Descoped:** held notices as a brief section — the 08:00 digest and Settings -> Attention already deliver them, and a brief section would carry watcher text across the stack boundary.

## Owner checks
Presence routing: set Settings -> Attention -> "Reply where you wrote last" to 30, write from Telegram, trigger a notice, see it arrive only there. Chat to Automation: open a chat that used tools, tap Automate, check the form's task, tools and network. Event triggers live (a real inbox folder and a watched page); held list after the 08:00 digest; the vertex checks in `post-deploy-checks-handoff-2026-12-12.md`.

## First file to open
`../autonomy/attention-policy.md` (item 1), then `../automation/chat-to-automation.md`.
