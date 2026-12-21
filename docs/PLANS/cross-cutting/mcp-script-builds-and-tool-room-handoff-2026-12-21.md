---
status: partial
date: 2026-12-21
---

# Handoff: script builds over MCP and the tool room (2026-12-21)

- **Branch / state:** `main` working tree, nothing committed or pushed. Include the rebuilt `backend/internal/transport/http/frontend_dist/index.html` with the frontend changes.
- **Built:** Phases 0 (logging), 1 (local), 2, 3. See the plan's "Built" section. Checks run: backend build/test/complexity, stacks module tests, `vue-tsc`, `npm test`, `npm run build`, `npm run test:visual`. Not run: `-race`; any live run.
- **Left, in order:**
  1. Owner deploys and retries one vertex chat; read the `tool schema fit` journal line; write the cause into `docs/learnings/agent-loop.md`; fix with a regression test.
  2. Phase 4 runs on vertex (away from :36 past the hour): the owner's sentence, a menu-picked script line, a cloud chat. Saving a script with calls needs the owner's passphrase.
  3. Phase 1 cloud guard (needs model context length from metadata); composition-level test over the app's real `run.ResolveOptions`; replay of the 08:07 run.
  4. D1 confirmed by the owner (inline calls found by the model, step-up save); accept ADR-0156 and ADR-0157 after the vertex runs. Check the model gets a real server's arguments right.
  5. `e2e/activity.visual.spec.ts` (mobile) fails on a relative-time/layout diff; check on a clean checkout before touching snapshots.
  6. **Added 2026-12-21 evening, `conv_20261221164624` (ledger entry in `docs/learnings/mcp.md`).** Built, uncommitted, checks run (`go test ./...` in `backend/` and `stacks/agents/`, complexity, harness): `answerExcerpt` in refusals of script calls and `propose_mcp_read`; `repeatedCallNag`. Not run: `-race`, any live run. Also built: `Corrective` refusals (ADR-0158, proposed; SPEC paragraph updated) so a draft refused with the answer does not trip the 3-failure bound. Decisions waiting on the owner: (a) accept ADR-0158; the run is still limited by the 16,384-token serving window (sieve fired at 22.8k characters), fixed only by the tool-room phases; (b) the guide is cut to 3,000 characters with the ~6 KB integrations JSON first: put prose before JSON, or let the guide size itself (`utils.go:45`), measure first; (c) saved MCP reads without knowing the arguments: a harness-side resolve step (probe with the owner's words, show the server's own offered names and metrics in the read form and in `propose_mcp_read`), then script drafts steered to a saved read; amends ADR-0154/0156, needs an ADR first. First thing to check: what `candidates` holds in a real answer (press Test on a read with a wrong name; the token cannot).
  7. **Also built (uncommitted, with tests; frontend rebuilt, `frontend_dist/index.html` changed):** the read form lists a tool's arguments and fills required ones (`params` on `ToolView`, `McpReadEditor.vue`); `Corrective` only when every panel piece has an answer. Checks run: `go test ./...` in `backend/` and `stacks/agents/`, complexity, harness, `npm test` (4,928), `npm run build`, `npm run test:visual` (680 passed, the known mobile Activity snapshot fails). Left: the guide cut (measure first: no recording holds a whole guide); ADR-0158 accepted together with 0156/0157 after a vertex `/script` run; commit and PR (git is the owner's).
- **Traps:** see the plan's section 6 and the 2026-12-21 learnings entries.
- **Open first:** `docs/PLANS/cross-cutting/mcp-script-builds-and-tool-room.md`.
