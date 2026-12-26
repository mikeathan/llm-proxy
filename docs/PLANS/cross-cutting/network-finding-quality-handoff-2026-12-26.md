---
status: partial
date: 2026-12-26
specs: [SPEC-003]
---

# Handoff: network findings that say what is wrong and how to fix it

**State.** Built, tested and on branch `network-finding-quality` (see its pull request). What shipped is in SPEC-003 2.172,
ADR-0194 and the 2026-12-26 entries of [`learnings/network-audit.md`](../../learnings/network-audit.md).

**Not checked: anything against real devices.** No scan, SSH login check or changed advice has run on the live network.

**Left, all needing the owner**

1. Replace the running binary, then switch **SSH login check, nightly** on (Network, Modules) if wanted.
2. After one audit: check the SSH lines on the device rows against `sshd -T` on a machine you control, and that no
   fail2ban jail counted the probe toward a ban.
3. Check that the Asus and Tapo steps match the screens of your models; they come from the makers' help pages.

**Known limits.** An old deep-check SSH result for this computer is replaced only by the nightly check or a new deep check.
The stored Ubuntu index covers only this computer's release. Ubuntu's data has no "not affected", so such a flaw reads "no
Ubuntu notice".

Delete this file once items 1 to 3 are done.
