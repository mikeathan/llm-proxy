---
status: partial
date: 2026-12-01
last_reviewed: 2026-12-02
related_specs: [SPEC-003, SPEC-005]
constitution_references: [V.2]
related_plans: [feature-builder-tier-a-design.md, feature-builder-tier-a-handoff-2026-11-30.md]
evidence: PR #349 (v0.151.0) merged and on vertex 2026-12-01; vertex chat conv_20261201192603 read through the admin API. Next steps built on branch scan-followups-and-assistant-fit (SPEC-003 2.95).
---

# Chat scan follow-ups: handoff

**Status:** partial. Item 6 (next steps after a scan, the owner chose mock A) is built on branch `scan-followups-and-assistant-fit`
with the home-fit fix, the npm audit, and three fixes from the vertex chat (SPEC-003 2.95). What is left is the owner's.

## Built (branch `scan-followups-and-assistant-fit`)

- `models.StepsResult` / `NextStep`, the `next_steps` event (attended web chat only), chips under the last answer (`NextSteps.vue`,
  `useNextSteps`). The first tool is `network_scan` (`scantool/next_steps.go`); any tool can return steps.
- `"device": "unlisted"` for an address the inventory does not hold.
- `prompts.FenceData` with a source: the right note for agent files, radio and this computer.
- Unknown command words refused in the web chat (`Registry.Unknown`); connector chats unchanged.
- Capability home fits 1280×720 and up; npm audit 16 → 4 (the rest is test-only, js-beautify upstream).

## Left, in order

1. ~~Owner: merge, deploy, check the chips on vertex~~ — done 2026-12-02 (#350 merged and deployed; the owner saw the chips work).
2. **Owner:** the #349 checks not yet done: Stop while a model loads, the stopped chat in the list, the Telnet false alarm (a services
   scan on .125).
3. ~~Next steps for other tools~~ — superseded 2026-12-02: the fixed rules ran dry after one tap, and the owner asked for suggestions
   the model picks. See [model-picked-next-steps.md](../assistant-ui/model-picked-next-steps.md) (ADR-0095), which replaces
   `scantool/next_steps.go`.
4. **Owner decision:** device names in chat (UI-only labels need no amendment; names to a model do).
5. Chips are live only: a reloaded chat does not show them again (not stored). Store them if the owner wants them after a reload.

## Traps

- The app always wires a scan digest; test both `scantool.run` paths (learnings: admin-ui 2026-12-01).
- `/word` at the start of a message is a command now: "/tmp is full" is refused with "There is no /tmp command".
- `ActiveModel().AskedAt` is written by tests without the manager lock; `-race` passed, keep it that way.
- `Drop` only acts when the session's last message is the held one; a replaced turn waits for the old one to exit first.

## First step

Open the PR for `scan-followups-and-assistant-fit`, then the vertex checks above.
