---
id: ADR-0140
title: A broadcast notice goes to the connector the owner last wrote from, only within a window the owner sets
status: accepted
date: 2026-12-12
subsystems: [autonomy, communication]
supersedes:
superseded_by:
---

# ADR-0140: A broadcast notice goes to the connector the owner last wrote from, only within a window the owner sets

## Context
`docs/PLANS/autonomy/attention-policy.md` rule 6 delivers "on the preferred channel: the channel you used most recently within X minutes (presence), else the configured
default". The plan's Remaining Work left it unbuilt because the owner had not chosen. On 2026-12-12 the owner asked to finish every listed item, which this takes as yes to
the plan's own recommended behaviour, kept off until switched on.

## Decision
- **One in-memory fact:** the configured name of the connector the owner last wrote from and when (`attention.Presence`). It is noted only for a message that passed the
  webhook's secret check, the owner check and the rate limit, so a stranger or a flood cannot move the owner's notices.
- **One reader:** `attentionSend`. A delivery with no connector type, no configured name and no digest mark (a notice that would go to every connector) is sent to that one
  connector when it was seen within `attention.presence_minutes` and is still configured. If that send fails, it goes to every connector as before.
- **Off by default** (`presence_minutes` 0, and only while the policy is on). Max 1440.
- **Never moved:** a notice that names its connector (an automation's report target, a reminder's chosen type), the held-messages digest, and approvals (their own path, ADR-0137).
- **Memory only.** After a restart the next notice goes to every connector, as before the policy; the owner's next message starts it again. No file, so nothing to reset.

## Rejected
- **Persisting the last channel:** a stale value after a restart would send to a channel the owner left days ago; a restart-reset costs one broadcast.
- **Noting presence from the web UI:** the web UI always shows a notice anyway (plan rule 6); the question is only which connector.
- **Routing the digest by presence:** the digest is time-driven and groups by the target each notice had; moving it would change what a held notice meant.

## Consequences
- A notice sent right after the owner wrote from one connector reaches only that one, so a second device on another connector (mail) does not get it until the window passes.
- Two connectors of the same type are told apart by configured name, not type.
