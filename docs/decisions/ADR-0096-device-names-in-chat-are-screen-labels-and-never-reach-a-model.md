---
id: ADR-0096
title: Device names in chat are screen labels and never reach a model
status: accepted
date: 2026-12-02
subsystems: [admin-ui, network-audit]
supersedes:
superseded_by:
---

# ADR-0096: Device names in chat are screen labels and never reach a model

## Context
The owner names devices on the Network page ("Office NAS"). The inventory's rule (`models/device_inventory.go`, the `Name` field)
keeps that name on screen only: never in a finding, a prompt or a message. Chat answers about the network therefore name addresses
("Telnet is open on 192.168.50.125"), which the owner has to map to devices by hand. The #349 handoff left "device names in chat" open:
names shown only by the UI need no amendment; names sent to a model would.

## Decision
We will show the owner's names in chat as labels the UI adds after rendering, beside the first mention of each named address in an
answer (`labelAddresses`, `useChatDeviceLabels`, SPEC-003 2.100). The model still reads and writes addresses only. A label is
only a name the owner typed (never a maker or a name a device announced), escaped as text, never added inside code, and the stored
conversation, copies and anything sent anywhere keep the model's text unchanged. The owner chose this on 2026-12-02 over sending names
to a model.

## Consequences
- An answer reads "192.168.50.125 (Office NAS)" on screen; the rule on the `Name` field stays true with no amendment.
- The model cannot act on a name: "scan the NAS" still needs the address. A later wish for that is a new decision (see below).
- The chat reads the device inventory once per five minutes while answers are shown; with no Network stack there are no labels.

## Alternatives considered
- **Names to local models only, typed names only.** "Scan the NAS" would work and nothing leaves the house, but it amends the rule,
  and a name in a prompt is text the model may repeat into reports and messages. Not chosen; open to the owner later.
- **Names to every model.** Names would leave the house with every network chat on a cloud model, and announced names would be
  untrusted text in the prompt. Rejected.

## Links
- SPEC-003 2.100; handoff `docs/PLANS/cross-cutting/feature-builder-tier-a-handoff-2026-12-02.md`; ADR-0077 (no name leaves the house).
