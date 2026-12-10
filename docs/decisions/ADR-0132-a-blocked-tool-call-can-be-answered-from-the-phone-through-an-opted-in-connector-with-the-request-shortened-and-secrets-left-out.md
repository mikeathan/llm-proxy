---
id: ADR-0132
title: A blocked tool call can be answered from the phone through an opted-in connector, with the request shortened and secrets left out
status: proposed
date: 2026-12-10
subsystems: [communication, guardrails]
supersedes:
superseded_by:
---

# ADR-0132: A blocked tool call can be answered from the phone through an opted-in connector, with the request shortened and secrets left out

## Context
A guardrail block makes the agent wait up to five minutes for the owner, and only the web UI could answer. A run started from a
phone, or left going, stalled until it timed out. The owner asked for approvals from the phone (cross-channel plan, Phase 3).
Decisions D3 (a longer unattended wait) and D4 (Always allow from Telegram) in that plan had recommended defaults.

## Decision
- **Opt-in per connector** (`remote_approvals` = `on`, off by default, a Settings toggle): the connector's own workspace's blocks are
  sent to its configured chat, as plain text with buttons. A new outbound message for every block is not something to turn on unasked.
- **What leaves the machine is limited.** The tool, its category and the reason are sent; the request is cut to 200 characters; any of
  the request, the reason or a remembered rule that matches `tools.ContainsSecret` is replaced by a fixed sentence. The message is
  sent with no parse mode.
- **Who may answer:** the same owner check as a message, run on the chat of the message the button is on and the user who pressed it.
  The configured chat is the one allowed sender, so this needs no linked-channels work.
- **One answer path:** `assistant.ResolveGuardrailDecision` for the web handler and the button, so whichever answers first wins and the late
  "allow and remember" rule is the same on both. A button's token is random, single use and tied to its connector; the pending table
  holds the newest 100 and lives in memory, so a press after a restart answers "No longer waiting".
- **Always allow is offered only when it would remember something,** and its confirmation names the rule and where to undo it (D4 as recommended).
- **The wait stays at the existing five minutes.** D3 (a 30-minute unattended wait that releases the run lane) is not built.

## Consequences
- The owner can unblock a run from a phone; a stolen Telegram session (with the webhook secret already needed to reach the handler) can
  persist a rule, as a signed-in web session can: the web decision route needs sign-in, not step-up (`transport/http/authenticate.go`).
- Redaction is pattern-based: a secret the patterns do not know is sent. The shortening and the opt-in bound that.
- A restart loses the pending table; the cost is one stale button.

## Alternatives considered
- **On for every Telegram connector** — a new outbound message per block without being asked.
- **Send the whole request** — arguments can hold commands, paths and tokens, and Telegram is a third party.
- **Require step-up for Always allow from the phone** — the web route has none; the phone is no weaker than a signed-in browser for this action. Revisit if the owner wants it stricter.
- **Persist the pending table** — a restart is rare and a stale button is harmless; not worth a store.

## Amendment (2026-12-10, review of #430): private chats only

Approvals are sent **only to a private chat**. `owner_user_id` limits who can *press*, but a question in a group is read by every member: the tool, the reason and
the shortened request. A connector whose `chat_id` is a group (negative ID) is skipped, with one warning in the log, and the settings form refuses the switch for it.
Reversible: allow a group again only with an owner-only way to send (a private message to `owner_user_id`) rather than posting in the group.

## Links
- Plan: `docs/PLANS/autonomy/cross-channel-conversations-and-remote-approvals.md` (Phase 3); SPEC-009 1.16, SPEC-006 1.14.
- Code: `backend/internal/core/remoteapprovals/`, `backend/internal/core/assistant/guardrail_resolve.go`.
