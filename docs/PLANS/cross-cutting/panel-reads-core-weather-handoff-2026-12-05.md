---
status: partial
date: 2026-12-05
last_reviewed: 2026-12-05
related_specs: [SPEC-008]
constitution_references: [II.10]
related_plans: [sources-and-panels.md, calm-agenda-weather-handoff-2026-12-05.md]
evidence: Owner, 2026-12-05, after the vertex chat conv_20261205132249 (a weather panel was refused and the assistant looked up the owner's town by IP address). Tests in stacks/agents/corereads_test.go, stackport/weather_test.go, weathertool_test.go, capabilities/build_test.go.
---

# A panel reads the weather (handoff, v0.174.0)

**Merged (checked 2026-12-09):** in #378 (`103d02d4`, v0.174.0). "PR open" and "owner to merge" below are history; the checks listed are still open.

**Branch:** `panel-reads-core-weather`, from `origin/main` at v0.173.0. **Pushed; PR #378 is open, not merged.** ADR-0118 is `accepted` (2026-12-05); SPEC-008 is 2.18.

## Built
1. Agents stack requires the Weather port; the host gives it (`app/stacks.go`). The port carries days (`WeatherDay`).
2. A closed list of core reads a panel may name (`stacks/agents/corereads.go`, `weather` only), served from the port, added to `panelData` and never to `ListTools`. `propose_panel` is offered only once a server or source can be read (the weather alone never adds its ~3.25 KB to every request).
3. One answer shape for the chat tool and the panel read, held by a test on each side (`WeatherAnswerHourKeys/DayKeys`).
4. A refusal names what a panel can read and says never to look up the owner's place; `weather`, `propose_panel` and `propose_source` say the same.
5. Capabilities: "Read the weather at your saved place (built in)" under Your services, and the same panel sentence first on the Build line.

## Checks run
`go build`, `go vet`, `go test ./...`, `go run ./tools/check-complexity/` in `backend`; `GOWORK=off go vet` and `go test -race ./...` in agents, sdk, newsroom, radio, reminders, network; `./scripts/check-agent-harness.sh`. **Not run:** anything on vertex; `npm test`, `npm run build` and the visual suite (no frontend file changed).

## Left (in order)
1. **Owner:** review and merge the PR.
2. After deploy, on vertex: ask the assistant for "a dashboard panel with today's weather" and add the card; confirm it shows the saved place's hours, survives a restart and does not name the place.
3. Decided, no code: weather stays dropped on a small window (every stack tool already is; see the ADR); no network-policy block on location lookups (see the ADR's rejected alternatives).
4. Not fixed, found in the same chat (see `docs/learnings/mcp.md`): `check_setup {"kind":"source"}` with no name errors instead of listing; the stuck detector treats a "Not executed" call as a repeat; `check_setup` does not list the weather.

## Traps
- The Agents manifest's ports are pinned by `TestStack_ManifestIsValidAndItsPortsArePinned`, and `newAgentsRig` must give the port (`checkPorts`).
- Dynamic-tool descriptions are bound at 1,024 bytes; `propose_source` sat at 1,000.

## First file
`stacks/agents/corereads.go`.
