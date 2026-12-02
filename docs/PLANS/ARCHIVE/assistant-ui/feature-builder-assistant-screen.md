---
status: complete
date: 2026-11-30
last_reviewed: 2026-12-02
related_specs: [SPEC-003, SPEC-006, SPEC-007]
related_plans: [cross-cutting/feature-builder-tier-a-design.md, cross-cutting/feature-builder-tier-a-handoff-2026-12-02.md, assistant-ui/assistant-calm-mobile.md]
evidence: Mocks approved by the owner 2026-11-30 (option B, with a quiet phone); checks listed in Built.
---

# The assistant screen for the Feature Builder (A7, first slice)

**Status:** complete (2026-12-02): the A7 slices, the panel per agent profile and the draft card are merged; "Change it" on the card is built (SPEC-003 2.100). The vertex look is in [the Tier A handoff](../../cross-cutting/feature-builder-tier-a-handoff-2026-12-02.md). Archived. Was: partial — the capability home, the phone's quiet first screen, the panel, `/can` and the setup card for a scan range are
built on branch `feature-builder-assistant-screen` (uncommitted; the owner has not approved a commit). The same card for a granted folder is next.

Mocks: option B (capability home, quiet phone) was chosen by the owner on 2026-11-30 and built; the static mock files were deleted once the work was built (the visual specs in `frontend/e2e/` are the record).

## Problem

The owner: users must learn how to use the Feature Builder, the assistant page looked unfinished (desktop empty state parked low on
the left, the phone's composer had a floating + and a muddy send button, three tall starter buttons took a third of the screen), and
a phone must stay calm: "for desktop is good but not for mobile, too noisy".

## What is built

- **One backend view.** `capabilities.BuildPanel` (`backend/internal/core/capabilities/panel.go`): four areas (Files, Network, This
  computer, Reminders), each line ready, needs you or off, with the fix and where it is made (`fix_to`). Availability is the set of
  tools the chat is shown for that workspace (`toolpolicy.Resolve` over the registry, then the guardrails), so a line cannot say ready
  for a tool the model cannot use. `GET /admin/api/capabilities?workspace=` serves it (`handlers/capability_handlers.go`,
  `app/capability_panel.go`). It reads only.
- **`/can`** (`core/commands/can.go`): the same panel as text for a connector (without the workspace, scan ranges and folders: a
  connector's message leaves the house). The web composer opens the sheet instead of printing.
- **Screen.** A roomy screen: the capability home (cards by area). A phone: a heading, one line and one button; the list opens from the
  button, the + menu, the tools row or `/can`, as a bottom sheet (a right-hand panel on a roomy screen). The phone composer is one box
  with the + and send inside its border. The hard-coded starter prompts are gone.
- **External-access tag** follows a granted-folder change at once (`useExternalAccess`, one shared list the grants panel writes).

- **Setup card, scan range.** A refused scan (outside the ranges, or none declared) becomes a typed `models.SetupNeeded`; an attended web chat gets a `setup_needed` event and a card with exactly that block, what it covers, and **Add range, passphrase**. `PUT /admin/api/netaudit/scope` now asks for the passphrase when it widens (G2; it did not before); `POST /admin/api/netaudit/scope/preview`.

## Checks run

`go build ./...`, `go test` on the touched packages and the full tree, `go run ./tools/check-complexity/`; `npm test`, `npm run
build`; `e2e/assistant-capabilities.visual.spec.ts` (new) and `e2e/assistant.visual.spec.ts`; the full `npm run test:visual`
(failures outside the assistant listed in the handoff). **Not run:** the live service on vertex; `-race`.

## Remaining Work

1. **The setup card for a scan range is built** (second slice, same branch): see SPEC-003 2.86. The passphrase is asked in the chat (the app's one confirm dialog opens over it); `mode` stays the tool argument (owner: whatever is consistent). **Left for the card:** the vertex check, and restoring a card after a reload (it is live-only). **The same card for a granted folder is built** (SPEC discovery-panel 2.87, branch `feature-builder-folder-setup-card`).
2. **The panel reflects the agent profile: built** (SPEC-003 2.92): `GET /admin/api/capabilities?profile=`.
3. Run it on vertex: the panel for a workspace with a real grant and real scan ranges; `/can` from Telegram.
4. The rest of Tier A, in [the handoff](../cross-cutting/feature-builder-tier-a-handoff-2026-11-30.md): A3 slice 2, A6, the
   Automations page grouping, A8.
