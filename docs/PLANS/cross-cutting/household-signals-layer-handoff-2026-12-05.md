---
status: partial
date: 2026-12-05
last_reviewed: 2026-12-05
related_specs: [SPEC-003, SPEC-006, SPEC-008]
constitution_references: [I.2, I.5]
related_plans: [household-signals-layer.md]
evidence: Design written 2026-12-05 from nodeherder specs 034/035 and llm-proxy core/weather; no code changed, no git state changed.
---

# Household signals: handoff

**Parked 2026-12-07 (owner):** the providers (weather, bins, warnings, fuel) are read from nodeherder, which already has them, over MCP; this plan is set aside and nothing is built here. Answers given before parking, in case it reopens: D7a yes (an always-on refresh loop, opt-in per signal); D7b yes (postcode or address to a third party, one on-screen disclosure per signal); D5 the owner would get the WhenIsBins token, Met Office Warnings and Fuel Finder credentials. ADR-0119 stays `proposed`.

**Status:** partial. Design only.

- **Branch and state:** `household-signals-exploration` in the worktree `/Users/mikeathan/dev/llm-proxy-signals`, from `origin/main` (b467e118, v0.175.0). One docs-only commit, not pushed. No PR.
- **Built:** nothing. **Checks run:** `./scripts/check-agent-harness.sh` (see the final message for its result). No build or tests were needed or run.
- **Left, in order:** (1) owner answers D1 to D7 in [the plan](household-signals-layer.md); (2) approve or refuse the two Constitution-level points (D7) and research R1 to R4 (listed under its Remaining Work); (3) accept ADR-0119; (4) phase 1, the layer and the weather move.
- **Traps:** the Fuel Finder pull is at least 168 s and may exceed the 1 MiB Fetch cap; WhenIsBins forbids repeated lookups and reminders from provisional answers; the WhenIsBins token is required for a scheduled refresh; the Met Office Warnings key is a different subscription from the weather key; NWS is rejected for the User-Agent rule.
- **First file to open:** [household-signals-layer.md](household-signals-layer.md).
