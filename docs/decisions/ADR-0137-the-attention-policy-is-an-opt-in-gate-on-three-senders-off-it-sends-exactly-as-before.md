---
id: ADR-0137
title: The attention policy is an opt-in gate on three senders; off, it sends exactly as before
status: accepted
date: 2026-12-12
subsystems: [autonomy, communication]
supersedes:
superseded_by:
---

# ADR-0137: The attention policy is an opt-in gate on three senders; off, it sends exactly as before

## Context
`docs/PLANS/autonomy/attention-policy.md` (proposed 2026-10-04) wants one gate for every proactive message: quiet hours, a daily budget, a digest, a cap on urgent
messages. The agenda follow-ups (ADR-0117) made the assistant message the owner on its own, so the gate is no longer hypothetical. Re-traced 2026-12-12: a message
reaches the owner through `CommunicationTools.NotifyAll` / `NotifyAllPlain` from `notify_user`, the stacks' Notify port (reminders, the agents watch, newsroom), the
follow-up sender and the netaudit alerts, or through `connectorNotifier` (reports and failure notices of an automation, by connector name). The owner answered the
plan's open decisions on 2026-12-12.

## Decision
We will build `core/attention`: a pure engine (`Decide`: low is always digested; urgent passes quiet hours up to a cap a night; normal waits in quiet hours or over
the daily budget) and a service that delivers, or holds the message in one small file (`attention.json`, at most 200 held, 7 days, same-topic messages merged), and
sends one digest per route at the digest time. The owner's decisions:

- **D1: off until switched on.** The shipped state is no `attention:` block. With it off, `Submit` is the sender's own call: same text, same connector, same error, and nothing is
  stored. Switching it off sends what was held at the next check. When it is on, an empty field reads as the plan's defaults (22:00 to 07:30, 6 a day, digest 08:00, 2 urgent a
  night). The zone is the Reminders timezone, stated once.
- **D2: only the system and approvals may mark a message urgent.** The agent cannot: `notify_user` keeps its manifest unchanged (no `urgency` parameter, so no schema tokens in
  every turn), and every message from it is normal. No producer of an urgent message exists yet (the approval flow sends through its own path), so the rule is built and tested
  and waits for one.
- **D4: automation failure notices go through the policy as normal, grouped by automation.** The one-hour per-automation cooldown stays; a held notice keeps its reservation.
- **Reminders always deliver** (SPEC-011 promises the time the owner gave).

Routed: `notify_user` from an unattended run (automation, follow-up, delegate; `models.IsUnattendedRun`), automation failure notices, follow-up answers. A `notify_user` in a turn with the owner in the chat (the web chat or a chat app) is a direct reply and is never held. **Not routed**, on purpose: reminders and every other message of the stacks' Notify port; the reports an
automation was told to deliver; netaudit alerts (Constitution I.6, I.8, I.10 fix their rate and "told only after sent"); direct replies to a message the owner just sent.

## Consequences
- With the policy off nothing changes: pinned by tests (`notify_user` answers the same sentence and an error still means "not delivered"; a failure notice keeps its cooldown).
- When on, `notify_user` answers "not sent now, queued for the digest" for a held message: not an error and not "sent" (`prompts.NotifyHeldResult`, Constitution II.13).
- A digest is plain text in fixed words with each held body cut to 300 characters; a held message keeps the connector its sender named, so a digest never widens a send.
- One more small file (`attention.json`) in the data folder, erased by a factory reset; one more goroutine (`attention.Service.Run`), started with the app and tethered to its context.
- Not built: presence routing ("the channel you used last"), `/mute` and `/snooze` commands, "held" on a Today view, the autonomy spend cap (needs the ledger plan), and any producer of
  urgent messages.

## Alternatives considered
- **Wrap `NotifyAll` itself** — would route reminders, reports and network alerts too, which the owner did not ask for and Constitution I.6 to I.10 constrain.
- **An `urgency` parameter on `notify_user`** — a schema edit costs tokens on every turn, and the model would over-use it.
- **Policy on by default** — changes what the owner receives on deploy; the owner chose off until switched on.

## Links
`docs/PLANS/autonomy/attention-policy.md`, ADR-0117, ADR-0068, SPEC-009 1.20, `docs/SPECS/reminders.md`, `backend/internal/core/attention/`.
