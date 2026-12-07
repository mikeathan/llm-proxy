---
status: partial
date: 2026-12-05
last_reviewed: 2026-12-05
related_specs: [SPEC-003, SPEC-011, SPEC-013]
constitution_references: [I.1, II.14, III.8]
related_plans: [assistant-ui/assistant-calm-mobile.md]
evidence: Owner, 2026-12-05, after v0.171.1 was merged and deployed: do the calm-assistant leftovers, the alternatives and what is worth doing around them, and simplify the UI there.
---

# Calm assistant, weather and snooze: handoff (v0.172.0)

**Merged** as #376 (v0.172.0) and deployed. Follow-up branch `assistant-header-and-large-results` (v0.173.0, one bar on a wide screen, SPEC-003 2.111) is in its own PR.

## Built
- **Failed chats are tagged in the list** (`SessionBrief.failed`, derived from the stored last message by `models.EndsInFailure`; the list re-reads when a run ends).
- **Try again with another model** on a failed turn (`ChatBubble.vue`), and **Undo on a memory save**: only entries the save created carry an id, so a merged save is never undone.
- **Weather:** one shaped reading (`core/weather/reading.go`) feeds a dashboard Weather card (`GET /admin/api/weather`, cache only), a `weather` assistant tool (no place name, "saved place") and one weather line in the Telegram brief summary (never the place). ADR-0116.
- **Snooze** for a scheduled reminder (10 min, 1 hour, 3 hours, tomorrow) through a new `snooze` route in the Reminders stack (SPEC-011 1.8).
- **Assistant page:** the close button is gone from the page (the workspace tabs already lead elsewhere); it stays on the ask panel. Fixed a CSS class that did not exist (`border-border`) which broke the Vite build of the page in the visual suite.
- **Design only:** ADR-0117 (a follow-up is a timer the Reminders stack fires by id; the core holds the task). Nothing of it is built.

## Checks (run 2026-12-05 on the uncommitted tree)
- Backend `go build ./... && go vet ./... && go test ./...`: clean. `go run ./tools/check-complexity/`: OK, 49 baseline functions, no new violation.
- Stack modules agents, newsroom, radio, reminders, network, sdk with `GOWORK=off` vet and test: clean.
- `npm test`: 445 files, 4081 tests passed. `npm run build`: OK (`frontend_dist/index.html` regenerated).
- `npm run test:visual`: 518 passed, 21 failed: design gallery 16 (8 themes x 2 sizes, a gallery that renders none of the changed components), models 4, Newsroom "Not for me" tap area 1. The same groups are recorded as failing on main in the models and quiet-UI notes; none was re-run on a pristine tree, so treat "failing on main" as the earlier record, not a fresh measurement.
- `./scripts/check-agent-harness.sh`: PASS.
- **Finding, not fixed:** with seven capability areas (the Web area shown) the empty-chat home is 14 px too tall at 1280x720 whichever area is open, because the row of area names wraps. The new spec pins only that the weather line adds nothing beyond Network's three lines.

## Left, in order
1. **Owner:** accept or change ADR-0116 (place left out of the phone line; the weather tool has no `Reach`, so network scope does not hide it: a guardrail call).
2. **Owner:** ADR-0117 needs a yes before any build (may a stack fire a core run by id? limits D1; lane kind D4).
3. ~~Desktop one-bar header and the three doors (N8)~~ and ~~the 14 px home overflow~~: built in v0.173.0.
4. ~~Large Result Storage Phase 1 step 1~~: this line was wrong. Step 1 was done 2026-10-21 and the rest of Phase 1 is parked until a measurement of `fetch_url` cuts (see `agent-loop/large-result-storage.md`, Remaining Work). The measurement was made 2026-12-07 (no answer hurt), so the spill stays parked and nothing is owed here.
5. Vertex checks after deploy: the Weather card with the real saved place, a Telegram brief with the weather line, snooze on a real reminder, a failed turn's Try another model.

## Traps
- `write()` on an existing file overwrites it whole; restore from git if it was meant as an edit (it cost one file here).
- A tool with `Reach` must have a `Gate`; the weather tool has neither on purpose.
- The visual suite has failures that also fail on main; triage each against the pristine tree before blaming this branch.

## First file to open
`docs/decisions/ADR-0116-*.md`, then `backend/internal/core/weather/reading.go`.
