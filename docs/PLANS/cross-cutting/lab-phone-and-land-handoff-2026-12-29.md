---
status: partial
date: 2026-12-29
last_reviewed: 2026-12-29
related_specs: [SPEC-003]
related_plans: [lab-realism, lab-engine-2]
related_adrs: [ADR-0211, ADR-0208]
evidence: Owner, 2026-12-29 - text under the picture halves a phone's view; open inputs should be compact and quick to close; land round cities is empty and wrong; a real place looks invented past 1.5 km; the tsunami never reaches the beach.
---

# Handoff: the Lab on a phone, land with uses, real country and the tsunami

**State:** on `main`, **uncommitted** (nothing was committed or pushed). Include the rebuilt
`backend/internal/transport/http/frontend_dist/index.html` in the commit. It replaces the handoff of 2026-12-28 (#571, merged).

## Built
SPEC-003 2.187, ADR-0211: land uses (`lab/land/use.ts`), the country round a real place out to 8 km
(`utils/lab/cityLand.ts`), a phone that shows the picture and the play bar (`lab/phoneRoom.ts`), compact inputs that fold
on an action (`LabInputs.vue`), and the incoming wave no longer taken out at the field's edge (`lab/water.ts`).

## Left, in order
1. Commit and deploy (needs the owner's yes).
2. Owner on a real phone, and in Safari: the folded and opened inputs, the picture's size, how fast a real city runs, and
   the tools button in the corner of a picture.
3. Far buildings differ by land type (flat industrial roofs, towers in centres): approved, not built. Today they are paint.
4. Bridges: approved, not built. Runways are drawn as road ground and were not looked at.
5. Seen, older than this work: a bomb's late cloud is nearly black and fills the picture; a warning banner above the
   experiment is not counted in the picture's height (`LAB_AROUND_PICTURE`), so open inputs then run under the play bar.
6. Build the island experiments again and see that the model uses `form`; ask for ships and see `fx.ship`.

## Traps
`docs/learnings/admin-ui.md`, the lines of 2026-12-29. A headless test browser draws in software and an experiment then
runs about six times slower; `--use-angle=gl-egl --ignore-gpu-blocklist --enable-gpu` uses the graphics card. The place
lookup is a `POST`, which the admin token is not used for without the owner's yes: a test gives the coordinates itself.

## Open first
`frontend/src/lab/land/soil.ts`, where far built-up ground is painted.
