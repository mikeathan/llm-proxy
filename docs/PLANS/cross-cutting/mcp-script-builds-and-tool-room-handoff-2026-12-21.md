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
- **Traps:** see the plan's section 6 and the 2026-12-21 learnings entries.
- **Open first:** `docs/PLANS/cross-cutting/mcp-script-builds-and-tool-room.md`.
