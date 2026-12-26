---
id: ADR-0189
title: A device that does not answer is unchecked, not fixed, and the monitor watch remembers across restarts
status: proposed
date: 2026-12-25
subsystems: [network-audit]
supersedes:
superseded_by:
---

# ADR-0189: A device that does not answer is unchecked, not fixed, and the monitor watch remembers across restarts

## Context
A read-only look at the running service (2026-12-25) found the network module saying "all right" when it did not know:
- A computer that was switched off at night had its problems marked fixed, and "returned" when it came back.
- The router's log delivered nothing for weeks, yet the modules that need it read "working": `MonitorWatch` kept its 24-hour clock in
  memory and the service restarts most days, so the limit was never reached.
- The Overview said "quiet" with 27 problems open and offered nothing to do.

## Decision
1. Findings of a device that does not answer are **kept for 14 days** and marked not checked (`ScanBaseline.Away`, `away.go`). Findings that
   come from a record, not from the device (`recordChecks`), are not kept. A device away longer drops out as before.
2. The monitor watch **saves what it knows** (`network-monitors.json`): last good time, stopped, told. After a restart a working part gets 30 minutes
   before it can be called stopped, and time with the service off is not counted.
3. A network with a stopped monitor is never called quiet: the Overview says **Partly blind**.
4. The Overview lists at most four kinds of problem to do first (`nextsteps.go`). Low and informational findings and plain open ports are left out.
5. **The daily check-in is removed.** Alerts that a monitor stopped now survive a restart, which was its useful part.

## Consequences
- Trends and weekly counts leave out accepted findings; days recorded earlier keep the old count, so the line steps down once.
- A monitor that has never worked reads "working" for its first limit (24 hours for the router's log).
- Nothing reports that the whole computer is down, except a weekly summary that does not come.
- A stored `daily_check_in` setting is ignored on load.

## Alternatives considered
- **Keep findings of an absent device for ever** - a device that was given away would stay on the list.
- **A "waiting" state for a monitor that never worked** - a third state to explain for one day's gain.
- **Keep the check-in, off by default** - a daily message that says "all is well" trains the reader to ignore it.

## Links
- Plan: [`network-overview-and-trust.md`](../PLANS/cross-cutting/network-overview-and-trust.md); SPEC-003 2.162.
