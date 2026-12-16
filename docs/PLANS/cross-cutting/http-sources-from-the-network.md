---
status: active
date: 2026-12-16
last_reviewed: 2026-12-16
related_specs: [SPEC-008, SPEC-003, SPEC-006]
constitution_references: [I.5, II.3, V.2]
related_plans: [garmin-and-service-presets.md, panel-actions-and-service-discovery.md, feature-builder-discoverability.md, network-nearby-discovery.md]
evidence: Owner request 2026-12-16 after #463 merged and deployed ("invesitgate how to do more http sources discovery in network and integration in ui"), then "it can be on demand ... as for where it belongs i will leave that to you for design and architecture following security and correct layering ... i have a air filter connected to the network being able to discover and hook on its api endpoints would be good just by discovery ... as for the rest i trust your recommendations" and "spend time on how to make the ui related to all the better, visually clean, user friendly, and reactive as well". Code read the same day - stacks/agents/presets.go, sources (sources.go, discover.go), certpin.IsLANHost, mcpclient AuthKind, stacks/sdk ports (LAN, LANDevice, HTTP), stacks/network/webprobe/checks.go, core/netaudit (finding.go, portlog.go, nearby), handlers netaudit_devices and netaudit_nearby, app/app.go WriteTimeout, frontend types/netaudit.ts, useNearby, SourcePresets, SourceDetail, SourceDiscover, DeviceRow.
---

# HTTP sources found on the network

**Status:** active. Built on 2026-12-16 in the working tree of `main`, **not committed** (git waits on the owner). Decision record:
[ADR-0148](../../decisions/ADR-0148-web-services-found-on-the-network-start-an-http-source-and-find-reads-asks-the-usual-device-paths.md).
Contracts: SPEC-008 2.24, SPEC-003 2.136, Constitution I.5 (proposed wording).

## What was asked

Find HTTP services on the owner's network, on demand, and hook onto their API endpoints, "for example an air filter"; make the UI clean,
friendly and reactive. The design and layering were left to the agent.

## What was built (differs from the first draft of this plan)

| Piece | Where | Note |
|---|---|---|
| The list of web services found | `frontend/src/domain/foundServices.ts`, `composables/agents/useFoundServices.ts` | **On the screen, not a core route** (the first draft's `GET /netaudit/web-services`): scan results are per automation, and the device list and Nearby already reach the screen. Fixed tables for usual web ports, non-web ports, kinds by port and by mDNS type |
| *Found on your network* in the new-source chooser | `components/agents/SourceFoundServices.vue`, `SourcePresets.vue`, `SourceDetail.vue` | Loading, empty, unavailable and error states; Look again (Nearby look, then the device list again); recognised first; Added links; Show all; filter past 12 |
| A device's web ports as *Use as a source* | `components/netaudit/DeviceRow.vue`, `router/routes.ts` `toNewSourceAt`, `AgentSources.vue` `?base=` | `addressOfBase` keeps only a plain http or https base |
| Find reads asks the usual device paths | `stacks/agents/sources/probe.go`, `discover.go` | Only with no description, no typed path and a home-network address; 28 fixed GETs, 3 s each, 20 s in all; JSON only; catch-all dropped; 401/403 listed as needing a sign-in |
| Search bounds | `discover.go` `specTryTimeout` | A description place that hangs is passed over after 8 s; a whole search ends within about 40 s |

The first draft's decisions: D1 (no new stack port) holds, and goes further (no new route at all). D2 (LAN presets) is **not built**: the
probe covers devices without a preset. D3 (new nightly web checks) not built, as recommended. D4 changed: the nightly check is unchanged, but
the on-demand Find reads now asks a table of device paths (ADR-0148). D5 (capability panel line) not built, as recommended. D6 (the assistant
is not told of found services) holds: nothing found reaches a model.

## Checks run (2026-12-16)

- `cd backend && go build ./... && go test ./...`: pass. `go run ./tools/check-complexity/`: OK, no new violations (it scans `stacks/` too).
- `cd stacks/agents && GOWORK=off go vet ./sources && GOWORK=off go test ./...`: pass. Mutation checks: the catch-all rule, the per-try
  limit and the home-network gate each fail their test when removed.
- `cd frontend && npx vitest run`: 509 files, all pass. `npm run build`: pass (lint, contrast). `npm run test:visual`: 660 pass before the
  last two visual specs were added; the two new specs pass at both widths.
- **Not run:** a real device. The table's paths come from each project's documentation and were not asked of a real WLED, Shelly, AirGradient
  and so on.

## Remaining Work

1. **Owner:** review and commit (git is read-only for the agent). The build changed `backend/internal/transport/http/frontend_dist/index.html`;
   it goes with the commit.
2. **Owner:** the Constitution I.5 wording is a security-review item (the probe's table and bounds); merging is the approval.
3. **Vertex check:** Agents, Tools, HTTP sources, Add a source: the chooser lists devices with web ports; pick the air filter and see
   what Find reads offers. If it offers nothing, note its maker and model: an air filter may have no local HTTP API at all (several talk only
   to their maker's cloud, or use CoAP or a UDP protocol), which no HTTP source can reach. Add a learnings line with what it found.
4. **Not built, owner's call:** a fresh port sweep from the chooser (Look again asks Nearby only; a scan still starts on the Network page);
   LAN presets (Home Assistant, Jellyfin) with verified paths; more table entries once a real device shows the need.
5. When 1 to 3 are done, harvest into ADR-0148 (accepted) and archive this plan.
