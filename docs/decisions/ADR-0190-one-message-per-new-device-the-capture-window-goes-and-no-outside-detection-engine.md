---
id: ADR-0190
title: One message per new device, the capture window goes, and no outside detection engine is added
status: proposed
date: 2026-12-25
subsystems: [network-audit]
supersedes:
superseded_by:
---

# ADR-0190: One message per new device, the capture window goes, and no outside detection engine is added

## Context
The owner asked for less noise and for unified tools that do more for less. Measured read-only on the running service (about five weeks, 47 to 50 alerts):
- Every new device gave two messages within a minute: "1 new device" and "scanned on arrival: it has 0 (or 1) open ports". Three of the second kind
  were repeats after a restart, because the list of scanned devices was in memory only.
- 19 were "Radio listening stopped", one per service restart. Radio is off and gets its own review; nothing of it changes here.
- 14 of 30 devices carried the tag "Not heard on router DNS" on their row.
- The capture window was last used on 2026-11-18. It counts broadcast frames on one link and no other part reads its result.

## Decision
1. **One message per new device.** The scan on arrival writes the open ports to the device's own record and sends a message only when it found
   something worth a look. A record newer than the device's first sighting means "done", so a restart repeats nothing. A device
   that did not answer has no record and may be tried again within its first hour. The scan on arrival looks at the short port list, so the first
   audit after it is the baseline (`DevicePortRecord.Arrival`): ports the arrival scan never looked at do not count as opened.
2. **The capture window is removed** with its helper action, route, parser and store. This amends SPEC-014 I.11 (a narrower catalogue). The traffic
   look (`capture_host`) stays: it is the only view of what this computer itself talks to.
3. **`catalog.Retired` names removed actions.** A rebuild replaces the helper's binary and leaves the installed action list as it was
   (`setup.sh`), and the stored switches may name the action too. Both skip it; any other unknown id is still refused.
4. **The device list** shows a picture of what a device probably is (`DeviceKindOf`: the router, the owner's name for it, what it announces, its
   ports, its maker), one line of maker and address, and whether it is online. Rare actions are behind More. A device not seen for a month waits in a
   folded group, unless it is new, important or has a problem. The kind is a display hint: no check reads it.
5. **No outside detection engine or alert manager is added.** See below.

## Consequences
- A clean scan on arrival is silent; the device's row says "No open ports" with the time, or "Not scanned yet" when it did not answer.
- **What can no longer be seen:** which devices send ARP, DHCP, mDNS or IPv6 neighbour frames at a given moment, on a press. It never watched by
  itself. What still covers part of it: a changed router hardware address, one address held by two devices, and IPv6 discovery (all from the
  neighbour table, at each presence check). Lost with no
  replacement: the list of DHCP servers that answered during the press, and addresses of another network (a leaking VLAN).
- `network-capture-window.json` stays on disk until a factory reset, which still deletes it.

## Alternatives considered
- **Suricata or Zeek** - they need a copy of the network's traffic. Without a mirror port they would see this computer only, for 2 GB or more of memory.
- **CrowdSec** - reads logs and blocks. fail2ban already does this here, and ADR-0023 keeps the service out of the logs.
- **nuclei as a library** - a large dependency whose checks overlap the nmap scripts already run; web checks were removed in ADR-0029.
- **Alertmanager** - its grouping and "do not repeat" ideas are what decision 1 applies; the program itself is one more service to run for a few
  alerts a week.
- **Per-device mute** - after decision 1 there is nothing left to mute; accepting a finding already exists.
- **Keep the capture window hidden** - an action nobody can reach in a program that runs with a raw-socket capability is the worst of the three.

## Links
- Plan: [`network-overview-and-trust.md`](../PLANS/cross-cutting/network-overview-and-trust.md); SPEC-003 2.162; SPEC-014 I.11.
