---
status: partial
date: 2026-12-12
last_reviewed: 2026-12-12
related_specs: [SPEC-003, SPEC-007, SPEC-009, SPEC-011]
related_plans: [agenda-reminders-and-followups, attention-policy, autonomy-ux-design, cost-and-savings-ledger, cross-channel-conversations-and-remote-approvals]
evidence: Code and plans re-read 2026-12-12; ADR-0117, ADR-0137; commits e68cff09 and 85167cf7 on post-deploy-journal-checks-2026-12-12.
---

# Agenda UI and the rest of the autonomy follow-ups: handoff

**Status: partial.** The backend of the Agenda and the attention policy is built. What is left is the Agenda/Today UI (slice E, the large one) and four items that wait on a design, a plan or an owner call. Nothing here was declined by the owner except the GPU eval, which is not part of this work.

## Branch and commit state

Branch `post-deploy-journal-checks-2026-12-12`, pushed with the PR that carries this file (see `git log --oneline main..HEAD`). Merge after #442 (v0.208.4). Two commits carry this work: `e68cff09` (follow-ups record why they ran, run-lane kind `followup`, the preemption fix) and `85167cf7` (the attention policy). The earlier commits on the branch are docs for the post-deploy checks.

## Built (do not rebuild)

- **Snooze** for reminders and follow-ups (SPEC-011 1.8, 1.9; `stacks/reminders`, `core/followup`).
- **`RunReason`** recorded on the run history entry, never in a prompt (`models/workspace.go`); **lane kind `followup`**, preempted like an automation through `runlane.Kind.Preemptible()` (SPEC-007 1.28). A preempted follow-up is no longer reported finished early (`automation/oneoff.go`).
- **Attention policy**, off by default (ADR-0137, SPEC-009 1.20): `core/attention` (engine, held store, digest loop that sends outside its lock), `attention:` in settings.yml, a Settings -> Attention panel, gates on `notify_user` from unattended runs, automation failure notices and follow-up answers. Reminders, automation reports, netaudit alerts and attended chat turns are not routed.
- Checks run: `go build`, `go test ./...`, `-race` on `attention`, `automation`, `toolregistry`, `app`, `check-complexity`, `npm test`, `npm run build`, `npm run test:visual`, the harness check. **Not run:** a live check on vertex (below).

## Left, in order

1. **Live check of the attention policy on vertex (owner or a session with vertex access).** Settings -> Attention on; an automation's `notify_user` in quiet hours; read `attention.json` in the data folder; wait for the digest. Also: the owner to confirm follow-up answers go through the policy (the agent chose it; flip in `followUpSender.Send`, `backend/internal/app/followups.go`). Owed from the earlier follow-ups work: one "check again in 15 minutes" request must list `open`; the vertex workspace id is `workspace-1`; the `fu-test*` test chats are still there (deleting them needs the owner's yes).
2. **Slice E, the Agenda/Today UI** (`agenda-reminders-and-followups.md` Phase 4: Agenda view, "Next up" on Today, create/edit/snooze/cancel). **Blocked by `autonomy-ux-design.md` (status `proposed`, Phases 0 to 3 not started):** that plan's Phase 0 inventory and information architecture come first, then wireframes, then hi-fi on `/design`. Needs from the owner: review of the information architecture and wireframes. Do not build screens before it. Run `npm run test:visual` for any UI change.
3. **Attention Phase 4 (UI and controls), same blocker:** a "held for digest" list on Today, the "why" panel (`RunReason` is already recorded for follow-ups), and `/mute` and `/snooze` commands, which also need `cross-channel-conversations-and-remote-approvals.md` Phase 1 (linked channels; the sender is decided in one place, `fromOwner` in `webhook_handlers.go`).
4. **Spend cap (attention D3):** needs the cost ledger (`cost-and-savings-ledger.md`, status `proposed`, Phase 0 "measure provider usage reporting" first). Owner decides the default (the plan suggests off, then $1 a day on first enable). Without the ledger there is nothing to compare against.
5. **Presence routing** ("the channel you used last"): rule 6 of the attention design, **not decided**. A held message keeps the connector its sender named today. Needs an owner decision, then a small change in `attention.Service` (digest route) and the senders.
6. **A producer of urgent messages:** the engine passes urgent messages through quiet hours up to a night cap, but nothing marks one urgent. The approvals flow sends through its own path (`core/remoteapprovals`, `SendWithActions`). Routing it through the policy is an owner call (Constitution I.10 style rules do not cover it, but a held approval would break the flow).
7. **Smaller:** `RunReason` rendered into a prompt only when a second producer (a goal tick or an event trigger) needs it; the "why" view for it is part of item 3.

## Traps found

- A grep of `backend/` misses `stacks/` at the repo root (snooze looked unbuilt because of it).
- Two connector addressings exist: `NotifyAll` takes a connector **type**, an automation's notice a configured **name** (`connectorNotifier`). `attention.Notice.ByName` carries which; a held message must keep it or its digest widens to every connector.
- `notify_user`'s manifest is unchanged on purpose (a schema edit costs tokens on every turn). An attended chat turn must bypass the policy (`models.IsUnattendedRun`).
- Failure notices run inside a lane job: nothing in the policy may hold a lock across a network send.
- `npm run build` rewrites `backend/internal/transport/http/frontend_dist/index.html` (new asset hashes; the assets are untracked); past PRs commit it.
- The `ls` command in this shell is aliased to a decorated listing; do not capture its output into a path.

## First command

`sed -n 1,60p docs/PLANS/autonomy/autonomy-ux-design.md`, then ask the owner whether to start its Phase 0 (inventory and information architecture) as a docs-only task.

## Rules from the owner

Break nothing and make nothing slower to fix something else. Git stays read-only except what the owner asks for. Never ask for a GPU window. Use the advisor before substantive work and before declaring done.
