---
status: partial
date: 2026-12-25
last_reviewed: 2026-12-25
related_specs: [SPEC-003]
constitution_references: [I.5, IV.4]
evidence: Read-only look at the running service on 2026-12-25 (v0.208.104) and its stored history. The new code has not run there.
---

# Network: trust what it says, and a simpler Overview

**Status:** partial (2026-12-25). Built and tested on branch `network-stack-rethink` (worktree, based on 61830e82), committed there, not pushed, not run live.
Why: [ADR-0189](../../decisions/ADR-0189-a-device-that-does-not-answer-is-unchecked-not-fixed-and-the-monitor-watch-remembers-across-restarts.md),
[ADR-0190](../../decisions/ADR-0190-one-message-per-new-device-the-capture-window-goes-and-no-outside-detection-engine.md).

## Built
- A device that does not answer keeps its problems, marked "Not checked since".
- The monitor watch survives restarts; the malware list counts as stopped when the router's log is.
- Counts leave out accepted problems; the weekly summary compares with a week ago, not with the oldest day.
- Overview: verdict (with "Partly blind"), what changed, do this first, three or four figures, what is watching.
- One message per new device; the scan on arrival is silent unless something is worth a look, and does not repeat after a restart.
- Devices: a picture of the kind, one clear row, rare actions behind More, *With problems* filter, *Not seen for a month* group.
- Capture window removed, with its helper action (`catalog.Retired` keeps old installs working).
- Removed: Daily check-in, the "Are we getting better?" panel, the new-device-check tile, the trend note.

## Remaining Work
1. **Owner:** point the router's remote log at this computer (UDP 5514) with DNS query logging. Three modules see nothing until then.
2. **Owner:** merge and deploy. The Lab work in the main checkout also edits `docs/SPECS/discovery-panel.md`, `docs/PLANS/README.md`,
   `docs/learnings/` and `frontend_dist/index.html`: expect a small conflict, and rebuild `frontend_dist`.
3. After a deploy: check the Overview the next morning; that the router-log modules are called stopped after 24 hours; that UDP scan and
   the traffic look still start (the helper ignores the old `capture_window` in its list); and that a new device gives one message.
4. **Radio, later:** the owner reviews it separately. "Radio listening stopped" is sent once per service restart (19 of about 50 alerts in five weeks);
   the Listening tab already offers to resume. Start in `stacks/radio/alerts.go` (`announceInterrupted`).
5. Internet view is on but shows no last run: not investigated.

First file to open: `backend/internal/core/netaudit/away.go`; for the device list, `frontend/src/components/netaudit/DeviceRow.vue`.
