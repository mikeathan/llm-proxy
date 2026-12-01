---
status: partial
date: 2026-12-01
last_reviewed: 2026-12-01
related_specs: [SPEC-003, SPEC-005]
constitution_references: [V.2]
related_plans: [feature-builder-tier-a-design.md, feature-builder-tier-a-handoff-2026-11-30.md]
evidence: Written 2026-12-01 with the PR for branch run-stop-and-scan-names (v0.151.0). The owner asked for the next-step suggestions only after that PR is merged.
---

# Chat scan follow-ups: handoff (next-step suggestions after a scan)

**Status:** partial. Items 1 to 5 of the owner's list and the Stop button are built on branch `run-stop-and-scan-names`
(commit pushed, PR open, not merged). Item 6 waits for that merge (owner, 2026-12-01: "6 after 1 to 5 is merged").

## Built (branch `run-stop-and-scan-names`, v0.151.0)

1. A loading local model is protected only while a caller asks for it (`loadingAskWindow` 15 s, `RunningModel.AskedAt`).
2. A Stop during the model wait is a cancel (`WaitForClient` returns `context.Canceled`), not "did not finish loading within 5m".
3. The chat message is saved before the turn waits (`ConversationService.Hold` / `Drop`).
4. `network_scan` adds `device: known|new` and `kind` per inventory device (`netaudit.DeviceFact`). Names and makers are **not**
   given to the model: `models.NetworkDevice.Name` says "never put in a finding, a prompt or a message".
5. Port rules that know their service by name stay quiet when nmap identified a different service (`exposure.services`).
7. Stop for the loaded model in System stats and on the Host health card (`StopRunningModelButton`, asked first).

Checks run: `go build ./...`, `go test ./...`, `go test -race` on `core/llm`, `core/chat`, `core/proxy`, `check-complexity`,
`npm test`, `npm run build`, `e2e/dashboard.visual.spec.ts` (with a new Stop case), the harness check. **Not run:** the full
`npm run test:visual` suite, anything live on vertex.

## Left, in order

1. **Owner:** merge the PR, deploy to vertex, then check live: stop a chat while its model loads and start another on a different
   model (it should start within about 15 s); the stopped chat stays in the list marked stopped; a chat services scan no longer
   says "Telnet open" for Dropbear on .125 and lists `known`/`new`.
2. **Item 6, next-step suggestions after a scan** (start only after the merge). Planned pieces already in the design: A7 suggestion
   chips and §5 "do it now, then offer to schedule" (`feature-builder-tier-a-design.md`; A6's draft card is built). New here:
   follow-ups drawn from the scan result in code (fixed sentences, never model text), e.g. "Deep-scan 192.168.50.10", "Check the
   device on port 23", "Run this every night" (the draft card). SPEC-003 change: **mocks and the owner's sign-off first**.
3. **Owner decision:** device names in chat. Today they cannot reach the model. A Constitution-safe option is for the chat UI to label
   addresses in a scan result with the inventory's names on screen only (no model input). Anything that gives names to a model needs
   an amendment.

## Traps

- `ActiveModel().AskedAt` is written by tests without the manager lock; `-race` passed, keep it that way.
- `Drop` only acts when the session's last message is the held one; a replaced turn waits for the old one to exit first.

## First step

Open the PR for `run-stop-and-scan-names` and its checks; after the merge, read `feature-builder-tier-a-design.md` §5 and A7.
