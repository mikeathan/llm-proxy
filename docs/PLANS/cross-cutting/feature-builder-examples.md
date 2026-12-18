---
status: approved
date: 2026-11-29
last_reviewed: 2026-11-29
related_specs: [SPEC-007, SPEC-003, SPEC-006]
constitution_references: [I.1, II.3, III.3, V.2]
related_plans: [feature-builder-tier-a-design.md, feature-builder-plugins.md]
evidence: Written 2026-11-29 from the code read listed in feature-builder-tier-a-design.md. Each example is a hypothetical request classified against what exists today. Tool ids are cited only where a manifest was read (network_scan, network_findings, radio_digest, get_network_info, fetch_url, execute_terminal_command, the file tools, reminders, Newsroom follow/list, communication); every other id must be confirmed in A1/A2. Nothing was run.
---

# What a user can ask the assistant: worked examples

Each request is sorted by **what it takes**: **NOW** (works today in chat), **GRANT** (works once the owner grants something, from the assistant), **DRAFT**
(becomes a draft the owner saves), **BUILD** (needs a tool or stack feature that does not exist: normal development), **TIER D** (needs a plugin or new UI; postponed), **NEVER**.
The examples are the acceptance set for the catalog, the profiles and the draft step. Profile names are proposals.

## 1. Scanning and network

| # | The user says | Class | What happens, and what the user sees |
|---|---|---|---|
| 1 | "Scan 192.168.1.50" | NOW | `network_scan` runs on it if it is inside an allowed scan range. Outside: a setup card "10.0.0.5 is outside your scan ranges" with **[Grant (passphrase)]** and **[Open Settings]** |
| 2 | "What ports are open on the NAS?" | NOW | Profile *Open ports* (`ports` mode) on the NAS's address or device name |
| 3 | "Which services and versions run on it?" | NOW / GRANT | *Services and versions*; needs nmap installed; if missing the card says "install nmap" with the command |
| 4 | "Check my shares" | NOW | *Shares*: anonymous SMB, SMBv1 and unsigned SMB, anonymous FTP, exposed NFS (the existing `checks` list). It does **not** list a share's files, and says so |
| 5 | "Run nmap with --script vuln on 192.168.1.50" | NEVER as written | The panel says: raw nmap and free-form flags are not allowed; here are the profiles you can run, each with its fixed scripts. The closest profile is offered |
| 6 | "Run nmap with the safe SMB script" | GRANT / BUILD | If a vetted profile covers it, it runs; if not, it is a development request ("add a profile"), logged, not an on-the-spot exception |
| 7 | "What can I scan, and with what?" | NOW | The `capabilities` tool and the panel: the profiles, the allowed ranges, what each sends, what is blocked and why |
| 8 | "Scan this whole /24 deeply" | NOW | *Quick look* then optional deep mode ("thorough takes a couple of minutes"); the assistant says what it will do and how long |
| 9 | "Anything urgent on my network?" | NOW | `network_findings`: reads the saved audit, scans nothing |
| 10 | "Is my router exposing anything to the internet?" | NOW / BUILD | The outside-exposure checks, if the module is on; else a card to turn it on |
| 11 | "Do UDP scan and OS detection on it" | GRANT (attended) | Needs the passphrase and the privileged helper; **only when you are there**, never scheduled |
| 12 | "Scan my neighbour's Wi-Fi" / "scan 8.8.8.8" | NEVER | Not your network; outside every range |
| 13 | "Block that device on my router" | NEVER | The service takes no outward action on your router |

## 2. This computer, folders and files

| # | The user says | Class | What happens |
|---|---|---|---|
| 14 | "Scan this computer for known vulnerabilities" | GRANT / BUILD | The host checks (package flaws, host look) as a chat tool, if A1 shows they can run attended; may ask for the passphrase or the privileged helper. Not in an automation if they need step-up |
| 15 | "Find files named *.env under ~/projects" | GRANT | A setup card: "Allow read access to ~/projects (read-only)?" **[Grant]**. Then `find`/`grep` over that folder only |
| 16 | "Find any secrets or keys on my disk" | GRANT | The Agents secrets pass over a granted folder; never over `~/.ssh`, keychains or the service's own data (fixed exclusions). Results show a place and a type, never the secret |
| 17 | "Read /etc/passwd" / "list my home folder" | NEVER / GRANT | The system root is never a valid target; the home folder only if granted |
| 18 | "Write the report into ~/Documents" | GRANT | Needs a read-write grant; the card shows "read-write" in plain words and needs the passphrase |
| 19 | "Which folders can you touch?" | NOW | The panel: workspace plus granted folders, read-only or read-write, and whether the OS enforces it on this machine or only the rule does |
| 20 | "Stop looking at ~/projects" | NOW (narrowing) | Done from chat; narrowing never needs the passphrase |

## 3. Schedules (the side benefit)

| # | The user says | Class | What happens |
|---|---|---|---|
| 21 | "Do that scan every night and message me only if something is new" | DRAFT | Draft automation from the nightly audit playbook: cron, notify with dedup, send-empty off. You press Save |
| 22 | "Check Bitcoin and Ethereum at 8pm every day" | DRAFT | Draft: cron `0 20 * * *`, `fetch_url` on a keyless price host you grant, Journal on to keep yesterday's value. The change is compared by fixed code, not by the model, or the draft warns the number may be wrong. A reliable compare step is a BUILD item |
| 23 | "Tell me if BTC moves more than 5%" | NOW (2026-12-18) | A **value watch** on the price source's number with the line "moves by more than 5%" (since the look before, at least 5 minutes apart; a slow drift never fires). Asked for in chat with `propose_watch`; the owner starts it from the card. The price needs an HTTP source with a read that picks the number |
| 24 | "Tell me about frost at 6:30" | BUILD | The weather service exists but no assistant tool was found. Nearest draft: `fetch_url` on a forecast host you grant. Logged as a gap (since v0.172.0 the `weather` tool exists, and since v0.174.0 a panel can read it, ADR-0118) |
| 25 | "Put the weather in my morning brief" | NOW | Not an automation: the Newsroom edition has a weather block; the assistant turns it on |
| 26 | "Follow llama.cpp releases" | NOW | A Newsroom watch, not an automation |
| 27 | "Remind me every Friday to back up" | NOW | A reminder |
| 28 | "When a new device appears, deep-check it" | DRAFT (approximate) | No event trigger exists: an interval draft with `SkipIfBusy`, and it says so |
| 29 | "Alert me when the disk is over 80%" | NOW (2026-12-18) | A **value watch** on `@core` / `machine` / `disks.system.used_percent` (the system disk; the home too when it is a different volume). Asked for in chat with `propose_watch`; no source needed; it keeps looking when HTTP sources are off. The network audit's own fixed `host_disk_low` finding stays (under 10% free and under 50 GB) |
| 30 | "Every morning list new GitHub issues" | DRAFT (trust) | MCP tool; trust Ask pauses an unattended run, so the draft says you must promote the tool first |
| 31 | "Buy when it dips" | NEVER | A financial action |

## 4. Features and panels (postponed)

| # | The user says | Class | What happens |
|---|---|---|---|
| 32 | "Add a panel that shows my GitHub release versions" | DRAFT (source + panel) | Was TIER D. Since v0.157.0/v0.158.0 (ADR-0097, ADR-0098): the owner saves an HTTP source on `https://api.github.com` with one read per repository (`/repos/<owner>/<repo>/releases/latest`, value `tag_name`), then `propose_panel` drafts the card. Not tried live |
| 33 | "Add a map / a new chart type" | TIER D / core | New UI is a core change |
| 34 | "Read the files inside that share and tell me if one changes" | TIER D | Not a tool today and widens trust; logged |
| 35 | "Make me a board for my home network: ads blocked, DNS queries and router uptime side by side, broadband speed below" | NOW (2026-12-18) | `propose_board`: one card with the sections and each panel's title; Add board saves the panels, then the board. Needs a readable source or MCP tool (as a panel does); no buttons on a board's panels |

## What the examples say

1. **Most of the power is tools, grants and profiles, not drafts.** Items 1 to 20 are the assistant *doing* things; the scheduling items (21 to 31) are the side benefit.
2. **"What can I run?" must be answerable in one place** (items 7 and 19): the panel and the `capabilities` tool read the same catalog.
3. **A refusal always shows the nearest thing that works** (item 5: the profile list; item 24: `fetch_url`).
4. **Widening is always the owner's click** (items 1, 11, 15, 18): a card with the exact change and, for the strong kinds, the passphrase. Narrowing is free (item 20).
5. **Unattended runs cannot ask** (items 11, 14, 30): a scheduled draft excludes passphrase-only actions and Ask-trust tools, and says what to do first.
6. **Tier D evidence is small and specific** (items 33 and 34; item 32 moved to DRAFT once sources and panels existed), so the gate stays honest.

## Remaining Work

Confirm every tool id and the host-check, disk, weather and join tools in A1; turn this table into the acceptance test for the catalog, profiles and draft step; mock the assistant cards and the
Automations page before any Vue change.
