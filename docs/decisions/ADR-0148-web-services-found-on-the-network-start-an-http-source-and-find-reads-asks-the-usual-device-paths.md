---
id: ADR-0148
title: Web services found on the network start an HTTP source, and Find reads asks the usual device paths
status: proposed
date: 2026-12-16
subsystems: [mcp, admin-ui, network-audit]
supersedes:
superseded_by:
---

# ADR-0148: Web services found on the network start an HTTP source, and Find reads asks the usual device paths

## Context
On 2026-12-16 the owner asked how the app could find more HTTP sources on their network and offer them in the UI: "service is just discovery
really, for example i have a air filter connected to the network being able to discover and hook on its api endpoints would be good just by
discovery as well other network service i have in local network". Discovery may run on demand, not only nightly. They left the design and the
layering to the agent ("following security and correct layering") and accepted the plan's other recommendations
([plan](../PLANS/cross-cutting/http-sources-from-the-network.md)).

What existed (read 2026-12-16):
- The Network stack already knows which devices serve the web: the device list holds each device's open ports from its last scan, and Nearby
  hears mDNS service types such as `_wled._tcp`. The source form could not use either.
- The address of a device never crosses into a stack: `stacksdk.LANDevice` carries a tag and the owner's name, never the IP.
- "Find reads" (ADR-0099) found reads only in an OpenAPI or Swagger description. Most small devices (an air monitor, a smart plug, a light)
  publish none, but answer JSON at a few paths their makers document.

## Decision
1. **The list is joined on the screen from two reads that already exist.** `domain/foundServices.ts` joins the device list
   (`GET /admin/api/netaudit/devices`) and Nearby (`GET /admin/api/netaudit/nearby`) into one row per web port, and marks a row that is
   already a saved source. A web port is one of a fixed set of usual ports, or a port Nearby heard with a web service type; known
   non-web ports (SSH, DNS, MQTT, ESPHome's own API and others) are never listed. What a service *usually* is comes from two fixed tables (a
   usual port, an mDNS type), and the screen says "Usually". A device is named by the owner's name, then its maker, then its address, never by
   what it said of itself. No new endpoint, no new port, and the model never sees the list.
2. **On-demand discovery is two presses the owner already has.** *Look again* asks Nearby for a fresh look (the existing step) and reads the
   device list again when it ends. Picking a service fills the form (address, a name, the category) and runs Find reads at once. The device
   row on the Network page links each web port to a new source on that address (`?source=new&base=`); the page accepts only a plain http or
   https base (`addressOfBase`).
3. **Find reads asks the usual device paths when there is no description** (`sources/probe.go`). Only when the usual description places hold
   nothing, the owner typed no path, and the address is on the home network (`certpin.IsLANHost`: a private, loopback or link-local address,
   a name with no dot, `.local`, `.lan`, `.home.arpa`). It asks a fixed table of at most 32 plain GETs (WLED, Shelly, Tasmota status,
   AirGradient, Elgato, Hue, Home Assistant, Jellyfin, Netdata, Glances, Prometheus, Syncthing, OctoPrint, AdGuard Home, Pi-hole and a few
   generic ones), one after another, each under 3 s and all under 20 s, with the source's own sign-in, through the guard. An answer is read only
   to tell JSON (at most 256 KiB); a path that answers JSON is offered under the table's own name and words, one that answers 401 or 403 is
   listed as needing a sign-in, and an answer that three or more paths gave byte for byte (a catch-all) is dropped. Nothing a device sent is
   offered, saved or shown to a model. The search stays a step-up route (Constitution I.5). Each description place also gets its own 8 s
   limit, so one that hangs no longer uses up the search: a whole search ends within about 40 s.
4. **The table holds reads only.** No path that changes anything (a relay, a command other than a status) may be added; a change to the table
   is a security review, as for the nightly web checks.

## Consequences
- The owner goes from a device to its endpoints in one press: pick it, and the paths that answered come ticked.
- A device the last scan did not see and that does not advertise over mDNS is not listed until a scan runs on the Network page; Look again
  asks Nearby only. The owner can still type its address under Any HTTP service, and Find reads probes it.
- A service on the internet is never sent a guessed request: its Find reads is unchanged.
- The names in the table say what a path *usually* is on such a device; the owner presses Test to see what this one answers.
- Must stay true: `TestDiscover_ProbesOnlyAHomeNetworkAddress`, `TestWellKnown_TableIsSound`, `TestDiscover_ProbeDropsACatchAllAnswer`.

## Alternatives considered
- **A core route that lists web services** (`GET /admin/api/netaudit/web-services`, the plan's first design) - it would have read the
  scan results stored per automation, which have no single "latest across the network", and added a surface. The screen already holds both
  lists, so a pure, tested join there is smaller and sends nothing new.
- **The Agents stack reads the inventory through a port** - it would carry device addresses into a stack, which `LANDevice` refuses by design.
- **New nightly web checks to recognise more services** - each is a security review and runs every night against every device; the on-demand
  probe asks only the device the owner picked, when they ask.
- **Probe every source, internet ones too** - a cloud API with the owner's key would get about 28 guessed requests carrying it.

## Links
- Plan: [http-sources-from-the-network.md](../PLANS/cross-cutting/http-sources-from-the-network.md) · ADR-0097, ADR-0098, ADR-0099 (Find reads),
  ADR-0146 (presets) · SPEC-008 2.24 · SPEC-003 2.136 · Constitution I.5.
