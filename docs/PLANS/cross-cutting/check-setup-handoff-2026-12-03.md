---
status: partial
date: 2026-12-03
last_reviewed: 2026-12-04
related_specs: [SPEC-008, SPEC-003]
constitution_references: [I.1, II.3]
related_plans: [feature-builder-tier-a-handoff-2026-12-02.md]
evidence: vertex conv_20261203193409 (list all films, cut answer) and the Garden humidity card error (2026-12-03); docs/learnings/mcp.md 2026-12-03; ADR-0102, ADR-0103, ADR-0104, ADR-0105.
---

# check_setup, the cut-list fix and kept panel readings (handoff)

Replaces the handoff for PR #362 (merged 2026-12-03); its open vertex checks are carried below.

## Branch and commit state
v0.163.0 is merged and deployed on vertex (HEAD 11f9f961 on `check-setup-and-kept-readings`). On top of it, **uncommitted**: v0.163.1
(ADR-0106: draft the fix at once as a card, not after a yes; one `stacksdk.DraftFixRule`). Nothing of v0.163.1 is committed, pushed or deployed.

## Built, and the checks run
- **`check_setup`** (ADR-0105, SPEC-008 2.7): `stacks/agents/setup_status.go`; one read-only tool listing every saved source, panel and
  MCP server with a status word, or one item in detail with its fix tool. No call is made. Source reads remember their last outcome
  (`stacks/agents/sources/outcomes.go`); `View.Health`, `panelViews.peek`. Its description names the saved items and no status (the
  core lists tools every step; a changing description breaks prompt caching).
- **A cut source list says what to offer** (ADR-0102): `pick_examples` (label-like keys first, plain short fields, each path checked by the
  picker) and a note that says the exact fix. v0.163.0 drafted only on a yes; vertex conv_20261204105618 showed the model asking in a sentence and the owner
  seeing no offer, so v0.163.1 (ADR-0106) drafts the card in the same reply. This reverses the owner's 2026-12-03 "no card I did not ask for" for a cut or missing answer; they are to confirm.
- **A panel piece keeps its last good reading** when a refresh finds nothing at its path (`View.KeepReadings`, `PieceView.Kept`, the card
  line "Last reading kept"); a failed call is still shown. A panel reads with no chat cap (`stackCaller` limit 0).
- Run: `go build ./...`, `go test ./...` (backend), `go run ./tools/check-complexity/` (no new violations), `GOWORK=off go test -race ./...`
  in `stacks/agents`, `npm test`, `npm run build`, `npm run test:visual` (21 fail in the design, models and newsroom specs, as on a pristine
  tree; none in panels), `./scripts/check-agent-harness.sh`. **Not run:** anything on vertex; a real model's use of the tool. v0.163.1: `GOWORK=off go test ./...` in `stacks/agents`, backend `go build` + `go test`, complexity and the harness check pass; no live model run.

## Left, in order
1. **Owner: review and merge, then deploy.**
2. **Owner edits on vertex (step-up, so only the owner can):** the `movies` read picks `Items[*].Name`, `Items[*].ProductionYear`,
   `TotalRecordCount` and drops `Fields=PrimaryImage,MediaSources`; the garden panel's `time_scope` becomes `last_24_hours` on both pieces.
   Or say yes to the assistant's offer and save the card.
3. **Vertex checks, with the local model and a cloud model (after v0.163.1 is deployed):** (a) "list all films on jellyfin" with the current read: the
   model says why in one line and a source card appears at once with the picks. Negative checks: a question a saved read answers, and an unrelated
   one ("remind me at 5"), show no card. If it drafts unasked, fall back to a chip (ADR-0095, ADR-0106 alternatives); (b) "my garden humidity card shows an error": the model calls `check_setup`, names the
   window as the cause and offers `propose_panel` with `replaces`; (c) the card keeps an old value with the note when the sensor is quiet;
   (d) from #362: "what is using my memory?" names real processes (check the service account can read other users' processes);
   the capability panel line under This computer; a terminal `curl` to the Jellyfin host is refused and names `source__jellyfin`.
4. **Owner decision:** a "Fix <name>" next-step chip on a degraded item (ADR-0105 leaves it out), and whether the inventory should go in the base
   prompt (core and SDK change; costs prompt space on every chat).

## Traps found
- `stacksdk.WithResultChars(ctx, 0)` sets nothing and does not clear a cap: pass the limit explicitly (`callTool`).
- The core lists tools on every step of a run: nothing that changes during a chat may be in a tool description.
- `ListTools` must never wait: `panelViews.peek` uses `TryLock`, so a panel being refreshed reads as "not read yet".
- A source read's outcome is keyed by its cache key: an edit starts clean; only a chat's own call may set or clear needs_picks.
- The chat's cut (`proxy.TruncateResult`) says "Use targeted tools", which sent a local model to the terminal; `proxy.ResultCap` never goes
  below 3,000; `stacks/agents` is not in `go.work`: build and test it with `GOWORK=off`.

## First thing to open
`stacks/agents/setup_status.go`, then `stacks/agents/sources/outcomes.go`.
