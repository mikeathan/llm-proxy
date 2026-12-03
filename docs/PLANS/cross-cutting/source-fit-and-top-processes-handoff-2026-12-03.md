---
status: partial
date: 2026-12-03
last_reviewed: 2026-12-03
related_specs: [SPEC-008, SPEC-003]
constitution_references: [I.1, II.3]
related_plans: [feature-builder-tier-a-handoff-2026-12-02.md]
evidence: vertex conv_20261203161436 and conv_20261203163101 and their run recordings (2026-12-03); docs/learnings/mcp.md 2026-12-03; ADR-0102, ADR-0103.
---

# Source answers that fit the chat, and top_processes (handoff)

## Branch and commit state
Branch `source-fit-and-top-processes`, from `origin/main` at 2c9a83b7 (#361). **Not committed, not pushed.** v0.162.0.

## Built, and the checks run
- **Source answers fit the chat** (ADR-0102, SPEC-008 2.6): `stacksdk.WithResultChars`/`ResultChars` (`stacks/sdk/ports.go`), set by
  `toolregistry.StackTools.CallTool`; `stacks/agents/sources/fit.go` keeps whole list items with `shown` and a note, else top-level keys,
  else the start of a text. `noReadFits` and `propose_source` say draft only when the owner says yes; `propose_source` gives a `[*]` example.
- **top_processes** (ADR-0103, SPEC-003 2.107): `platform/metrics/processes.go`, `core/tools/processtool`, `internal/app/processes.go`,
  manifest in `tools/manifests/system.json`, the This computer line, next steps, dropped on a small window.
- Run: `go build ./...`, `go test ./...` (backend), `go run ./tools/check-complexity/` (OK, no new violations), `GOWORK=off go test ./...` in
  `stacks/agents`, `go test ./...` in `stacks/sdk`, `./scripts/check-agent-harness.sh`. **Not run:** frontend tests (no frontend change),
  anything on vertex.

## Left, in order
1. **Owner: the terminal and a saved source's host (fix 4).** The terminal reached the Jellyfin host with curl and posted an `admin` login with
   an empty password. Options: (A) the terminal's command guard refuses a command naming a saved source's or MCP server's host or address,
   like its path guard; (B) the egress proxy denies those hosts to shells (needs `sandboxing.egress_proxy` on; only programs that honour
   `HTTP_PROXY`); (C) the terminal has no network in chat unless the owner turns it on; (D) words only (done in this branch).
   Recommendation: A. Needs the owner's choice (a network/guardrail change, AGENTS.md).
2. **Owner: review, commit, PR, merge, deploy.**
3. **Vertex checks:** (a) "list all movies from jellyfin" with the current `movies` read: the answer says "n of N items of Items" and the model
   offers a redraft and does not use the terminal; (b) after a redraft with `Items[*].Name`, the whole list; (c) "what is using my memory?"
   names real processes: check that the service account can read other users' processes (systemd `ProtectProc`/`hidepid` would hide them,
   and the answer would count them as unreadable); (d) the capability panel shows the line under This computer.

## Traps found
- The chat's cut (`proxy.TruncateResult`) keeps head and tail and says "Use targeted tools", which sent a local model to the terminal.
- `proxy.ResultCap` never goes below 3,000, so a test cap of 1 is 3,000.
- A new core tool can push the 8K first request over (`TestFirstChatRequest_FitsAnEightKWindow`); drop it on a small window.
- `stacks/agents` is not in `go.work`: build and test it with `GOWORK=off`.

## First thing to open
`git diff HEAD --stat` on the branch, then `stacks/agents/sources/fit.go`.
