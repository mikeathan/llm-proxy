---
status: partial
date: 2026-12-26
last_reviewed: 2026-12-26
related_specs: [SPEC-003]
constitution_references: []
evidence: Every link of the five Network sub-tabs opened against the running service's data (read-only), in both views, on desktop and phone sizes; also with a made-up alarm state.
---

# Handoff: the device as the hub of the Network pages

**Status:** partial (2026-12-26). Built and tested, in a pull request from branch `network-device-hub`. Why: [ADR-0191](../../decisions/ADR-0191-the-device-is-the-hub-of-the-network-pages-and-a-link-must-land-on-its-row.md);
the whole topic: [`network-overview-and-trust.md`](network-overview-and-trust.md).

## State
- Branch `network-device-hub`, on top of 34f361e4 (the Lab, #549), in a pull request.

## Left, in order
1. **Owner:** merge and deploy.
2. After the deploy, check that "This computer" is one device with its home address (needs `self` from the new server), and try the phone.

## Traps
- A folded list draws no rows: a new list of findings has to open itself for `FOCUSED_FINDING_INJECTION`, or links into it do nothing.
- The remembered choice By kind / By device is reset once (`PROBLEM_LAYOUT_VERSION`).

First command: `git log -1 --stat`. First file: `frontend/src/components/netaudit/DeviceLink.vue`.
