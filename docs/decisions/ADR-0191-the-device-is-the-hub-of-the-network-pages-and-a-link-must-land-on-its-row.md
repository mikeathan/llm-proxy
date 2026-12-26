---
id: ADR-0191
title: The device is the hub of the network pages, and a link must land on its row
status: proposed
date: 2026-12-26
subsystems: [network-audit, admin-ui]
supersedes:
superseded_by:
---

# ADR-0191: The device is the hub of the network pages, and a link must land on its row

## Context
The owner reported that problems are shown in several places with no way to reach the affected device, that findings overlap, that the pages are
wordy, and that the Simple/Advanced switch takes too much room. Measured read-only on the running service (27 open problems, 30 devices):
- **None of 29 links to a finding or a device's findings worked.** The findings are in folded cards, a folded card draws no rows, and the code that
  scrolls to the finding found nothing.
- All 14 devices under "Needs a look" on Traffic were there only for "asks the router for nothing", which is true of every device while the router
  sends no DNS log.
- This computer was two devices: its address (a scan) and `this-computer` (the host watch).

## Decision
1. **The device is the hub.** Every problem names its device and links to it; a device's row lists its problems and links to each, and to its
   traffic. One component names a device everywhere (`DeviceLink.vue`, from `deviceRef`).
2. **A link lands on its row.** The list that holds the target unfolds, and clears a filter or search that hides it. A target that is gone is said so.
   A link is drawn only when its target exists.
3. **Findings open by device**; By kind is one press away. The remembered choice was reset once, because the old default was stored as a choice.
4. **One count of problems** on every screen: "N to look at · M notes". New ports are named beside it, never added to it.
5. **One device, one id.** `GET /admin/api/netaudit/devices` says which addresses are this computer's (`self`).
6. **Simple/Advanced is one icon button, "Technical detail"**, with Help beside it, on the line of the sub-tabs on every screen size. Same stored
   choice for Network and Radio.
7. **Explanations are behind an information button**, not in the page. This refines ADR-0070 (the sub-tabs and the cards stay).

## Consequences
- The query `host` names a device on Devices and Traffic; `device` and `finding` name what Findings shows.
- "Asks the router for nothing" stays a note on the device's own page and is no longer a flag.
- An alert has no typed device. The page links the addresses in its text that belong to a known device; the text is written by this program. A daily
  tally (ports opened and closed, attempts the router refused) names no device in the data, so it leads to Findings or nowhere.
- A deep-check result that no audit has carried yet is listed on Findings and not in the Overview's count, until the next audit.
- The age of the open problems and last week's new and gone left the Overview. The server still sends them (`standing`).

## Alternatives considered
- **A page per device.** A second place for what the row already holds; the row opens in place.
- **Fix the links only.** The overlap and the count that differed per page would stay.
- **Keep findings by kind first.** One device's problems are then spread over many cards, which is the complaint.
- **Draw folded rows hidden, so links find them.** Every row of every card would be built for one link.

## Links
- Plan: [`network-overview-and-trust.md`](../PLANS/cross-cutting/network-overview-and-trust.md); SPEC-003 2.163; ADR-0070, ADR-0189.
