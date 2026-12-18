---
id: ADR-0118
title: A dashboard panel may read the weather through the Weather port, and a refusal names what a panel can read
status: accepted
date: 2026-12-05
accepted: 2026-12-05 (owner delegated the open calls to the advisor review the same day)
subsystems: [mcp, tool-registry, autonomy]
supersedes:
superseded_by:
---

# ADR-0118: A dashboard panel may read the weather through the Weather port, and a refusal names what a panel can read

## Context
On 2026-12-05 the owner asked the assistant for a weather panel. The assistant called the built-in `weather` tool, then drafted a panel with `tool: "weather"`
and was refused: a panel reads only a tool of an MCP server or an HTTP source (ADR-0097, plan decision P2 "network, radio, weather keep their own cards;
no stack-to-stack call"). The refusal said nothing about what a panel can read, so the model looked up the owner's address with an IP-address service and drafted
an Open-Meteo source with the owner's coordinates in its address, and the owner's "use the existing weather connector" had no answer. Weather is a core
service (ADR-0092), not a stack: P2 is a plan decision, not a Constitution rule, and giving a stack a read-only port over a core service is the repo's
existing pattern (the Newsroom's Weather, Home and Day ports).

## Decision
1. **The Agents stack requires the Weather port** (`stacksdk.PortWeather`, ADR-0092) and the core gives it `stackport.Weather{Source: s.weather}`. The port
   gains the coming days (`WeatherDay`, at most `MaxWeatherDays`, 5); an unknown high, low or chance is flagged, never zero.
2. **A closed list of core reads a panel may name**, in the stack (`CoreReadNames()`): today only `weather`. It is served through the port, from the service's
   cache (a panel refresh never forces a fetch; the service makes at most one upstream call per its cache time). The list is a security boundary: a test
   fails when a name is added without an ADR line and a port. It is **not** offered as a chat tool (the chat has its own `weather`); it is added only to the
   names a panel may read (`panelData`), so `propose_panel`, the preview, a saved panel and its refresh all accept it.
3. **One answer shape.** `{"hours":[...],"days":[...]}` with `stacksdk.WeatherAnswerHourKeys` and `WeatherAnswerDayKeys`, a value not known left out, the place's
   name and the attribution text not included, `stale` and `age_minutes` only for a last good reading. A test on each side holds the chat tool and the panel
   read to the same lists, so a path the model tried in chat reads the same value in a panel. The panel read's `hours` argument is 1 to 12 (default 12).
4. **A refusal says what can be read.** A piece naming something a panel cannot read gets the list of readable names, the three kinds of thing a panel reads, and
   "never look up the owner's place". The `weather` tool's header says the saved place is private; `propose_panel` and `propose_source` say weather is
   already readable and the place is never to be looked up.
5. **The assistant finds it.** The capability panel's Your services area lists "Read the weather at your saved place (built in)" when the chat is shown the
   tool, with the sentence "Make a dashboard panel with today's weather" when it can draft panels; the Build panel line offers the same sentence first.
6. **A transient weather failure keeps a card's last good reading**; "not set up" stays a refusal in the port's fixed words.

## Consequences
- P2 is amended: weather (only) is readable by a panel, through a port. Network and radio keep their own cards.
- No new listener, outbound call, credential or stack-to-stack call: the data is the core service's cached reading, behind admin sign-in, and the place's name
  and coordinates never cross the port into a panel answer.
- **`propose_panel` is still offered only once an MCP server or an HTTP source can be read** (measured: its description and schema are about 3.25 KB, on every
  request). The weather alone never offers it: a weather-only panel repeats the dashboard's Weather card, and `ListTools` cannot ask the port whether a place is set up
  (a path that cannot wait on a fetch). With a service connected the tool is offered and the weather can be combined with it. The cost per request is unchanged by this ADR.
- **Small windows, decided: no change.** A tool outside the built-in catalog (every tool of a stack) is already dropped on a small window
  (`toolpolicy.KeptOnSmallWindow`), so `propose_panel` was never there; the dead end is older than this change and a prompt note would spend the scarcest budget to
  repeat what the capabilities tool's hidden-tool fix already says. A saved panel still refreshes.
- **Location lookups, decided: no policy change.** The refusal no longer sends the model to an IP-address service, and the weather read removes the reason to look.

## Alternatives
- *A second chat tool `core__weather`*: spends dynamic-tool budget and tool-list space for a read the chat already has.
- *Any core tool readable by a panel*: a saved panel runs unattended on a timer, so each core tool needs its own privacy review; one reviewed entry at a time.
- *Weather as a card only*: leaves the assistant with nothing to say to "make a weather panel", and the dashboard Weather card cannot be combined with other readings.

- *Offer `propose_panel` whenever the weather can be read*: built first, and rejected by the owner: about 3 KB on every request of an owner with nothing connected, for a panel
  that repeats a dashboard card.
- *Offer it when a weather place is set up (a `SetUp()` on the port)*: a weather-only owner still pays the 3 KB for a duplicate, and the port contract and every fake change.
- *A prompt line "never infer the owner's location from an IP address"*: a business rule in a prompt (rule file: prompts hold no rules) that costs tokens on every chat.
- *A network-policy block on location services*: a list of hosts the model can route around, and every outbound request already shows the owner's address; false safety.
- *A latitude/longitude guard on `propose_source`*: the coordinates in the chat went out through `fetch_url` to the forecast host, which the guard would not have seen, and it
  would refuse legitimate APIs. The test that matters is the same request on vertex after deploy.
- *A `weather` description short enough to keep on a small window*: needs a measurement against `TestFirstChatRequest_FitsAnEightKWindow` first; not done.

## Amendment 2026-12-18 (proposed: in force when the owner merges the pull request that carries it)
**A second core read, `machine`, and a value watch may name a core read.** Owner decision R1c, option A (2026-12-18; Feature Builder rung 1, `docs/PLANS/cross-cutting/panels-rung1-threshold-alerts.md`).
- **The port.** `stacksdk.Machine` (`PortMachine`), one capability: this computer's resource use now. `Now(ctx)` answers CPU percent, memory percent
  ((total - available) / total) and how full two fixed volumes are, as numbers. The volumes are the system disk and the service account's home, by the names
  `system` and `home` (the two the network audit already checks); a home on the system volume is the same disk and is said once. **No path, mount point, volume label,
  device, process name or command line is ever in it**, because a mount point can hold an account name or a label the owner typed. A reading that failed has its
  `Has` flag false and is left out of the answer: it is never 0, so a "below" line cannot fire on it and a read that fails reaches the watch's blind path.
  Swap is not in it (the cached host reading does not hold it). CPU is the average since the core last asked, not an instant.
- **The source.** The core's cached host reading (`MetricsService.Host`, at most 2 s old). It reads no GPU, starts no program and never walks the process table;
  the process table and names stay in the attended-only `top_processes` tool. Only the Agents stack is given the port.
- **The read.** `machine` joins the closed list (`CoreReadNames`: weather, machine). The answer is keyed: `{"cpu_percent","memory_percent","disks":{"system":{"used_percent",
  "free_gb","total_gb"},"home":{..}}}` (`stacksdk.MachineAnswerKeys`), so a path to the system disk stays the same when home is missing. It is not a chat tool and, like the
  weather, never offers `propose_panel` by itself.
- **Watches.** A value watch may name a core read: `source` is `@core` (a saved source's name is lower-case letters, digits and hyphens, so no source can have it and no
  saved watch changes meaning), `read` is `machine`, `field` is one number of the answer. **No saved format changes**: the same `ValueWatchSetting` fields. A watch on
  a core read is checked when saved (the read, the port and the field) and read in fixed code through the same path language as a panel piece.
- **HTTP sources off.** Switching HTTP sources off stops the watches on sources only; a watch on a core read keeps looking, because a full-disk alert does not depend
  on a source. A message still goes only through the connectors the owner enabled, in fixed words around the owner's label and the number.
- **Lock down.** A machine read dials nothing. What lock down does to the connectors a message goes through is the Notify port's own behaviour and is not changed here.
- **Costs and bounds.** A look is one cached read and at most two `statfs` calls; the watch bounds (at least 5 minutes, at most 20 watches, 4 checks a tick) are unchanged.
- **Rejected:** a generic "read a core value by name" port (it dissolves the one-capability-per-port rule); a narrow disk-only port (the same adapter would be written again
  for memory and CPU); passing raw mount points (leaks account names and labels).

## Links
ADR-0092, ADR-0097, ADR-0110 (value watches), ADR-0103 (`top_processes`), ADR-0099, ADR-0116, `docs/SPECS/mcp-integration.md` 2.18, `docs/PLANS/cross-cutting/sources-and-panels.md` (P2), `stacks/agents/corereads.go`.
