# Autonomy UX, Phase 1 (scoped): the attention glance on /reminders, and the messages that exist today

Status: **decided by the advisor at the owner's request, 2026-12-12 (A built; B, C not)**. Scope is only what has a backend today: the attention policy (SPEC-009 1.20 to 1.23) and the
Agenda at `/reminders` (U1: no new route). Goals, Channels, Consolidation and the spend-cap screens are **not** designed here: their backends do not
exist, and designing ahead of reality is the plan's own named risk.

## 1. The attention glance on `/reminders`

The owner's question on that page is "what will reach me, and what is being held back?" Today that answer is two clicks away (Settings -> Attention).
Facts the server already gives: `GET /admin/api/attention/held` -> `enabled`, `digest_at`, `muted_until` (while muted), `items[]`.

| Option | What the owner sees | Backend change |
|---|---|---|
| **A. Status line** under the page header, shown only when it has something to say: `Muted until 14:00 · 2 held for the digest at 08:00 · Settings` | One quiet line; nothing at all while the policy is off or nothing is held or muted | none |
| **B. A plus quiet hours:** `Quiet hours until 07:30 · Muted until 14:00 · 2 held · Settings` | Same line, and it explains why a message was held | `quiet_until` on the held endpoint, computed by the engine (`InQuiet`, the Reminders timezone, wrap past midnight); present only inside quiet hours. SPEC-009 bump |
| **C. Dashboard card footer** | The same text as a last row of the `reminders` card | as A |

Phone behaviour (all options): one line that wraps to two; the link is the only control (no mute button: `/mute` is the verb, one place per action);
text, not a badge, so it reads in both themes and with a screen reader. Placement: between the page header and the tabs, so it is not mistaken
for a reminder row.

**Constraint:** Vue must never recompute quiet hours from the settings: the zone, the midnight wrap and the Reminders timezone are the engine's.

## 2. The messages that exist today (Telegram and any connector)

Current texts, verbatim from the code, with the one change proposed for each (none changes a prompt or a model request):

| Message | Today | Proposed |
|---|---|---|
| Digest | `Held while you were away (3):` then `• agent: …` per item, `(2 times, latest shown)` | keep; add the reason in a few words only when it is `muted` or `night limit`, because "why" is the thing a person asks after a mute |
| `/mute` reply | `Muted until 14:00. Ordinary messages wait for the digest; urgent ones still arrive. /unmute ends it.` | keep (it already says what happens and how to undo) |
| `/unmute` reply | `Unmuted: messages arrive as usual.` | when held items are waiting, add `N held; they arrive with the digest at 08:00.` |
| Reminder set | `Reminder 1 set for Mon 12 Oct 2026 20:00 Europe/London via telegram` | keep |
| Policy off | `the attention policy is off (Settings -> Attention), so there is nothing to mute` | keep |

Approval requests and follow-up results are owned by their own plans (cross-channel Phase 3, follow-ups) and are not changed here.

## 3. Decision (2026-12-12, by the advisor at the owner's request, as U1 was)

- **A: built** (`AttentionGlance.vue`, list tab of `/reminders` only; one muted line, nothing while the policy is off or nothing is muted or held, nothing if the
  read fails; the link goes to Settings -> Attention through `toSettings`). Text is always true in both orderings of mute and digest: it says "held for the
  next digest" and never a clock time while muted (Settings says "the next digest, which waits for the mute to end").
- **B: deferred.** Needs a server-computed `quiet_until` and a SPEC-009 bump; build it only if the owner asks why a night message did not arrive.
- **C: no.** The attention plan already defers a held-list card, and a footer adds a fetch to every board that shows the `reminders` card.
- **Digest:** only items held by the night limit (urgent, held overnight) are marked, as `source (urgent, held overnight)`; muted items are not (the owner muted them).
- **`/unmute` reply:** adds "N still held for the next digest." (no clock time: unmuting wakes the digest loop, which sends at once if it was due).
