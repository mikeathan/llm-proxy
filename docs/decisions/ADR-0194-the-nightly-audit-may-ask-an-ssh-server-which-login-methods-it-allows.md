---
id: ADR-0194
title: The nightly audit may ask an SSH server which login methods it allows
status: accepted
date: 2026-12-26
subsystems: [network-audit]
supersedes:
superseded_by:
---

# ADR-0194: The nightly audit may ask an SSH server which login methods it allows

## Context
Only the operator's deep check (ADR-0012) could say whether an SSH server accepts passwords, so most devices were never
judged, a key-only server was never recorded as good, and an old "accepts passwords" result stayed on the page after the
owner had turned passwords off. The owner chose to have the audit ask (2026-12-26). `ssh-auth-methods` is in nmap's
`intrusive` category because it starts a sign-in with a random user name, which the device logs; it sends no password.
fail2ban's installed `sshd` filter (1.0.2) counts that as one failure; its default ban needs five within ten minutes.

## Decision
We amend ADR-0012 for this one script. While the owner has switched **SSH login check, nightly** on (off by default), an
audit may run `ssh-auth-methods`, and no other intrusive script, against the SSH ports its own scan found, on devices inside
the scan scope. At most one attempt per device in twenty hours, failed attempts included, whatever starts the audit; a
device can be left out. An agent's tool call still refuses every intrusive mode. A server reads as "keys only" only when
the script listed its methods, `publickey` among them and no password method; anything else is "not checked".

## Consequences
Each checked device logs one failed sign-in from this computer a day; a stricter fail2ban than the default could block
it. The answer is for a made-up user, so a rule that allows passwords only for some users or addresses is not seen.

## Alternatives considered
- **Keep it manual** (ADR-0012) — most devices stay unchecked and old results stay.
- **A real user name per device** — no failed sign-in, but it must be set up and kept for every machine.
- **The TLS cipher script too** — dozens of handshakes a port; it stays in the deep check.
