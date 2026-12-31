---
status: partial
date: 2026-12-27
last_reviewed: 2026-12-27
related_specs: [SPEC-003, SPEC-008]
constitution_references: [II.3, III.3]
related_plans: [lab-improvements, lab-physics]
related_adrs: [ADR-0188, ADR-0193, ADR-0204, ADR-0207]
evidence: Owner, 2026-12-27 - "let's fix all the issues and suggestions in this branch. we don't want to reduce quality but for mobile come up with a dynamic resolution if possible". The review of the Lab's engine made the same day.
---

# The Lab's engine: the faults of its review, and what it suggested

**Status:** partial: built, not yet tried on a phone or by a model. Constitution II.3 (frames stay closed) and III.3 hold as before: all of it is library code inside the frame.

## Already there (not built again)
- Collisions and floating of solid things: `fx.world` (ADR-0193), which reads the water of `fx.water`.
- Fewer pixels on a slow device: `frontend/src/lab/stage/pace.ts`. It is extended, not replaced.

## Steps, in order, each test first
| # | Step | Accepted when |
|---|---|---|
| 1 | `heightAt` of water blends between cells | what floats by it moves without steps |
| 2 | X-ray, wireframe and section reach what is added later | a mesh added under X-ray is see-through, and whole again after |
| 3 | The closed tool button says that a tool is on | a mark and words; the name stays "View tools" |
| 4 | A page's own ground is not searched triangle by triangle at each move | measured before and after |
| 5 | A stage knows that it rests | no step ran and the camera stands |
| 6 | Dynamic resolution: fewer pixels only while things move, full at rest | a resting picture is at full sharpness; recovery does not swing |
| 7 | Contact shading in a resting picture, only where it is quick | off for good after one slow draw; colours as before |
| 8 | Waves of the sea on the graphics card (`waves:`); no needless uploads | `heightAt` agrees with what is drawn |
| 9 | `sea.float(object)` | rises, pitches and rolls; `rotation.y` stays the page's |
| 10 | Wakes behind what floats and moves | a ribbon that framing and Measure leave out |
| 11 | Ready-made ships and vehicles | no two faces on one plane; they float and join `fx.world` |

## Remaining Work
All steps are built (SPEC-003 2.183). Left, the owner's: a try on a real phone, and a page that a model writes with the new calls. The uploads saved for a water with no ground were not timed.
