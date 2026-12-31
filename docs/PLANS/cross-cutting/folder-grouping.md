---
status: partial
date: 2026-12-30
last_reviewed: 2026-12-30
related_plans: [lab-one-engine]
evidence: Owner, 2026-12-30 - folders with flat lists of files are terrible; group them by type or by what they do, in backend and frontend.
---

# Group flat folders by what their files do

**Status:** partial. Approved by the owner, 2026-12-30; phases 1 and 2 built.

## Found (2026-12-30)

- The Go rule exists: `.agents/skills/engineering-practices/SKILL.md`, "Package size cap (soft, ~15 `.go` files incl. tests)". 26 of 156 Go folders are
  over it. Largest: `internal/core/netaudit` 197, `internal/transport/http/handlers` 159, `internal/app` 123, `models` 103.
- No frontend rule about folder size was found. Largest by source files: `src/lab` and `components/netaudit` about 80 each, `src/types` 68,
  `constants` 48, `composables/netaudit` 44, `components/agents` 42.
- Nothing checks either, so the soft rule was not followed.

## Approach

1. **Make it a checked rule** for both sides: a folder over about 15 source files (tests beside them not counted on the frontend; counted in Go, as the
   rule says) fails the harness check, with a list of known debt that may only shrink, as the complexity check has.
2. **Group by what the files do**, not by file type: `lab/water`, `lab/sky`, `lab/stage`, not `lab/helpers`.
3. **Moves only.** No behaviour change in the same pull request; one folder per pull request; tests move to mirror the source.
4. **Order:** `frontend/src/lab` first, so the one-engine work lands in the right folders; then the other frontend folders; then Go.
5. **Go is not only moving:** a subfolder is a new package, so names must be exported and import cycles removed. Design each large package before moving.

For `src/lab` (about 80 files at its top): groups such as `stage` (view, camera, inputs, player, clock), `water` (water, surf, splash, wake, floating,
washing away), `sky` (weather, sky light, haze, shadows), `events` (strike, burst, ruins, lightning), `life` and `vehicles`. The exact file list is
written when the move starts; the build of the frame scripts (`frontend/vite/frameLibrary.ts`) is checked with it.

## Phases

1. The check and the frontend rule (harness passes with the debt list). 2. `src/lab` (tests, build, Lab browser specs). 3. Other frontend folders.
4. Go packages, one at a time (`go test ./...`).

## Remaining Work

Phases 3 and 4. Of phase 3, only the Lab's types are done (2026-12-31): `types/lab*.ts` moved into `types/lab/` (`types/lab.ts` is its `index.ts`, so
imports of `types/lab` stand); the built app was byte for byte the same; `src/types` went from 68 to 57 files. Phase 2 is built (2026-12-30): `src/lab` is `stage`, `camera`, `touch`, `page`, `sky`, `water`, `events`, `looks` and
`craft` beside the folders it had; the parts the frame is handed stay at the top. Moves only: each of the 11 built parts was byte for byte
the same before and after. Phase 1 is built (2026-12-30): check 14 of `scripts/check-agent-harness.sh`, the debt list
`scripts/folder-size-debt.txt` and the rules. The list also holds 11 folders under `stacks/`, which the count above left out.
