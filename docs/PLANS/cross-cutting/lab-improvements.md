---
status: partial
date: 2026-12-27
last_reviewed: 2026-12-27
related_specs: [SPEC-003, SPEC-008]
constitution_references: [II.3, III.3]
related_plans: [lab-experiments, lab-physics, lab-experiments-handoff-2026-12-25]
related_adrs: [ADR-0199, ADR-0200, ADR-0201, ADR-0202, ADR-0203, ADR-0204, ADR-0205, ADR-0206]
evidence: Owner, 2026-12-27 - "focus on the lab experiment. let's improve it. identify what new features and improvements we can bring in. for the UI and internal 2d and 3d engine". The 13 saved experiments read, and eight of their pages played on the real graphics card, the same day.
---

# Improvements to the Lab: its page, and its 2D and 3D engine

**Status:** partial. The owner said yes to both decisions and to all slices (2026-12-27), and added the camera. All of it is built (SPEC-003 2.180), with L2 of [`lab-experiments.md`](lab-experiments.md). Left: a try with a real model; no build has used the new rules yet.

## What was found
| # | Finding | Evidence |
|---|---|---|
| 1 | **Full screen makes an experiment smaller on a desktop.** | The lighthouse at 1440 × 900: 860 px wide in the page, 544 on the full screen. `MAX_WIDTH = 520` in `frontend/src/composables/ui/useFullScreen.ts` was chosen for widgets written for a card (ADR-0159, third amendment) |
| 2 | **There is no 2D engine.** Explanations are to be flat (`purpose.go`), and get a bare canvas | Both saved explanations (1,021 and 1,402 lines) write their own pixel ratio, resizing, text fitting, bars, arrows, picking and theme colours. Neither has `onRestart` |
| 3 | **Tuning costs a build.** | Solar system: "add a slider to control the speed", then "make the starting speed a lot slower". A change always writes the whole page again (`widgetsource.go`). That one experiment took 172k of the 308k output tokens counted for its model |
| 4 | **Names that do not exist fail late or in silence.** | `stage.size` in a tsunami page: the width of its wave is `NaN`, so the library takes its usual short one where half the sea was asked for. Before: `b.force`, `stage.onRestart`, `fx.box` used as a mesh. The check of a build (`check.go`) knows no name of the library |
| 5 | **A flat sea floor at sea level leaves a square sandbar** round the island | A height that ends at 0 is carried on beyond the square of `fx.land` and sinks by only 0.09 (`SINKS`, `land/relief.ts`). With a floor that goes down, the same page is right. `water.ts` mends this for its own square only (`atLevel`) |
| 6 | **Space has nothing of its own.** | The solar system wrote some 20 textures, rings, an air, stars and a Milky Way by hand: 1,128 lines |
| 7 | **Lightning and beams of light are written by hand** | The lighthouse: lightning of its own (it stopped that page once) and a beam of nested cones with hard edges |
| 8 | **The page's own inputs lie under the picture and the player**, below the fold at 1440 × 900 | The four scenes with sliders that were played (solar system, lighthouse, volcano, tsunami) |
| 9 | **The list is words only**, and titles are the cut-off request | `LabBoard.vue`, `LabBrief` |

Not findings: the crude trees in the tsunami page (a local model in 2,151 tokens); the two failed builds (both cancelled by hand).

## Slices, in the order proposed
| # | Slice | What | Accept | Size |
|---|---|---|---|---|
| C | **Camera** (the owner's, built) | It never goes under the ground or the water, and *Free* lets it; keys, a double press, views that are gone to (ADR-0199) | Over the ground whatever moves it, in the land, the sea and a page's own ground | Medium |
| I1 | **Repairs** | Full screen at the real width of the screen for an experiment, the picture filling the height; the floor of `fx.land` sinks when it lies flat at the level; the check names calls the library does not have, and the builder mends them in the same build | Wider on the full screen than in the page at 1440 and 1920; the saved tsunami has no sandbar, not built again; `stage.size` is caught, a page's own `stage.title` is not | Small |
| I2 | **Inputs of ours** | One call for a labelled slider, choice, switch and button, in every category. The page (not the frame's code) lays them out: beside the picture on a wide screen, over it on the full screen. Reset to the start | The lighthouse's inputs are in view with the whole picture at 1440 × 900 | Medium |
| I3 | **A 2D stage** (`stage2d`) | World coordinates and a camera with zoom and pan, sharp on any screen, theme colours; axes, legend, labels that do not meet, plots over time, heat maps with a measured scale, arrows, things to drag; the same player and `onRestart` | "Waves in a house", "Waves that meet" and "Spread of an illness" by the owner's model: right at the first try, and at most half the lines | Large |
| I4 | **Space, lightning, beams** | `fx.space`: planets by name, rings, air, a sun, a star field. `air.lightning` in `fx.weather`. `fx.beam`: a soft cone of light, stronger in rain and dust | The solar system in under 300 lines | Medium |
| I5 | **Changes as edits** | The builder may answer a change with replacements; the whole page when they do not fit | Lines the change does not name stay the same, byte for byte | Medium |
| I6 | **The picture may leave the frame** (needs decision D1) | Pictures in the list, save as PNG, compare two versions, and L2: the model sees its picture when the owner presses | See L2 | Large |

Later, each to be tried first: sound (the frame's policy lets a page make it; whether Play in the page unlocks it in the frame is not known); sharper shadows close by (one map of 2,048 covers the whole lit scene); real reflections in still water.
Not proposed: occlusion in every picture and true glass, which the code already notes as too slow (`sceneEffects.ts`, `sceneMaterials.ts`).

## Decisions for the owner (both answered yes, 2026-12-27)
| # | Question | Proposed |
|---|---|---|
| D1 | May the frame hand its picture to the page? ADR-0159 lets nothing out that carries data; an experiment holds none of the owner's | Yes, for the Lab only, when the page asks; to a model only at the owner's press (E4 stands) |
| D2 | May a page of the Lab tell our page its inputs (label, range, value), so that we lay them out? ADR-0188 turned down telling values | If no, the library lays them out inside the frame; the picture and inputs then share its size |

## Remaining Work
1. **Try it with a real model.** These lines of *Accept* are not measured: the three explanations right at the first try and at most half the lines (I3), the solar system under 300 lines (I4), how often edits do not fit (I5), and a change with the picture (I6). See the handoff.
2. The owner reads ADR-0199 and ADR-0201 to ADR-0205, which are proposed.

First file to open: [`lab-experiments-handoff-2026-12-25.md`](lab-experiments-handoff-2026-12-25.md).
