# Prompt placeholders: handoff

**Merged (checked 2026-12-09):** in #397 (`1b99a328`, v0.189.0). The "nothing committed" line below is history; item 1 (the profile audit) and more real scenes for framing are still open.

**Status:** partial (2026-12-09)
**Related:** ADR-0125, ADR-0124, SPEC-012 (prompt profiles), pitfall 88; CONSTITUTION II.13

## Where it stands
- Branch: main, **nothing committed or pushed** (the owner commits). Built the scene contract (`prompts/scene_contract.json`), `prompts.RenderPlaceholders` at catalog load, the Go and frontend tests that hold prompt and canvas together, the tolerant scene parser, a left-out-objects note, large-scene framing, and the solar-system visual test.
- Checks run: go build, go test ./..., check-complexity (no new), frontend npm test and build, the canvas visual spec (desktop and mobile), check-agent-harness. **Not run:** the full `npm run test:visual` (4 unrelated mobile specs fail on this machine, see the admin-ui ledger, 2026-12-07).

## Left, in order
1. **Audit the other profiles for words code owns** (`profiles/*.md`, `templates.go`). Candidates: the fence list `mermaid, svg or scene` (frontend `CANVAS_FENCES` also takes xml/html fences), and tool names the prompts call (`capabilities`, reminder tools, `write_file`). For tool names a Go test that each named tool exists in the registry costs no prompt budget; for the fence list, add it to the contract. Needs from the owner: nothing.
2. ~~Request-size margin~~ **done** (ADR-0126): memory is elastic, the size test is a ledger, the trimmed wording is restored.
3. ~~Torus and plane orientation~~ **done**: the prompt teaches `rotation` in degrees and that torus and plane stand upright.
4. ~~Large-scene framing~~ **reworked**: only far-off solids are cropped and the picture says so; still tuned on one real scene, so look at more.

## Traps
- zsh aborts a whole command line on an unquoted glob that matches nothing; use `rg`.
- The build rewrites `backend/internal/transport/http/frontend_dist/index.html`.

## First file to open
`docs/decisions/ADR-0125-*.md`, then `backend/internal/core/assistant/prompts/placeholders.go`.
