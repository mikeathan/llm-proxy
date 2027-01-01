---
status: partial
date: 2026-12-30
last_reviewed: 2026-12-31
related_specs: [SPEC-003]
related_plans: [lab-one-engine-handoff-2026-12-30, folder-grouping, lab-physics]
related_adrs: [ADR-0188, ADR-0193, ADR-0195, ADR-0213, ADR-0214]
evidence: Owner, 2026-12-30 - scenes break each time something is fixed; one engine that behaves the same everywhere; write the laws and the design for review.
---

# The Lab: one engine for every scene

**Status:** partial. The owner approved the laws on 2026-12-30 (with space added) and the recommendation on 3D water. Phases 2 to 7 are built as listed
under Built; phase 1 is built in part (not every law has a test) and phase 8 (3D water) is dropped.

The reports behind it are in the [handoff](lab-one-engine-handoff-2026-12-30.md).

## Why one fix broke another (2026-12-30)

1. Events called systems by hand, so every new event or kind of thing was another row of pairs, and a missed pair was a bug.
2. Living things had no lasting state of alarm: after a blast people strolled again.
3. One physics covered only `fx.world`'s things; city, land, water, plants, people and animals each kept their own state.
4. Pages guessed what the library did not say (a floor's height), and helpers invited a constant.
5. Nothing tested what a model's page does, so faults showed when the owner looked.

## The split

- **A page says** what is there, what each thing is made of, where it stands, and what happens (a wave, a fire, a blast, rain).
- **The engine decides** all behaviour. A page works out no physics and guesses no heights or scale.

## The laws

General:

1. Everything drawn is part of the world. A thing with no stated material gets one by what it is; nothing is left out.
2. The same material under the same effect does the same, in every scene and from every cause.
3. What happens to a thing stays (wet, burnt, broken, moved) until a restart, which puts everything back.
4. Nothing floats in the air, sinks through the ground or vanishes without a reason.
5. One scale and one gravity, set once by the place.

Water: runs downhill and finds its level; goes round what is solid and through gaps; is not created or lost except at sources, edges, soaking and drying;
pushes harder the faster and deeper it is; carries what floats and breaks what it can; leaves mud and wet behind; puts out fire.

Fire: starts where there is heat enough; spreads to what burns, faster downwind and uphill; does not cross water or bare stone; rain and water stop it;
leaves what it burnt black and weaker; makes smoke that goes with the wind.

Blast and impact: force falls with distance; what stands behind something solid is shielded; near, things break and burn; far, glass breaks.

Shaking: the ground moves and what stands on it sways; weak and tall things fail first; it stops when the quake stops.

Wind: moves what is light (smoke, snow, rain, leaves, cloth, spray), bends trees, drives waves and fire.

Rain and snow: fall only where nothing is overhead; wet or cover what they land on; collect in hollows and run off slopes; snow melts near heat.

Lava and other thick liquids: flow downhill slowly; set fire to what burns; turn water to steam and harden where they meet it.

Living things (people, animals): keep out of deep water, fire and walls; flee from danger they can see or feel; are swept away or gone where the harm is
great; **do not return to calm while the danger or its damage is there.**

Space: bodies move on their paths or under each other's pull, the same whether a moon, a probe or debris; with no air there is no drag, no sound or blast
wave, no smoke that rises and no weight where nothing pulls; fire needs air; water without air boils off or freezes; a star lights one side of a world and
leaves the other dark; what strikes a world leaves a crater by its size and speed. Gravity and air come from the place (earth, moon, mars, space,
underwater), and every law above reads them. `fx.space` scenes and `fx.world` places are under the same register and fields.

| Material | Water | Fire | Blast and impact | Shaking |
|---|---|---|---|---|
| Wood, paper, cloth, plastic, rubber, foam | floats if light; wet burns poorly | burns | breaks or is thrown | gives |
| Brick, stone, concrete | stands; falls to fast deep water | does not burn; blackens | cracks and falls | cracks first |
| Metal | sinks or floats by shape | does not burn | bends, is thrown | gives |
| Glass, ice | stands or floats | glass cracks; ice melts | shatters first | breaks |
| Earth, sand, ground | soaks, turns to mud | scorches | craters | slides where steep |
| Snow | melts into water | melts | scatters | slides |
| Plants | bends, is torn out | burns | falls | sways |

## Design

1. **One register of things.** Each entry: place, shape, material, and what it can do (move, break, burn, float, live). City houses, cars, people, land
   trees, animals and a page's own objects all register the same way; an object a page adds to the scene is registered for it.
2. **One set of fields** over the ground: water depth and speed, heat, pressure, shaking, wind, snow and wet. A cause (wave, bomb, lamp) only writes
   fields. It names no kind of thing.
3. **One step:** causes write, fields move by their own rules, each thing reads the fields and reacts by its material, the picture is drawn from the state.
4. **One state per thing**, kept with it and cleared by restart.
5. **Facts for pages:** ground and floor height, water filled by depth above ground, one metre. Helpers do what their name says with a constant.
6. **Method by size, same laws:** grids for land-sized water and fire, bodies for near things, particles for drops and pours.

**Kept:** the water, fire and Rapier solvers (ADR-0193), the looks, the camera. **Replaced:** the wiring from each event to each kind of thing.

## Decision: water in three dimensions

**Must water truly pour and leak in three dimensions** (through a floor, off a roof, inside a building)? Today's water is one depth per place.
**Decided (owner, 2026-12-30):** design the fields so it can be added, and build it last; it is the hardest and costliest part.

## Phases (each a pull request; acceptance in brackets)

1. Laws as tests on small generated set-ups, plus the owner's saved scenes as alarms (tests run; the list of laws that fail is written down).
2. Register and fields, with blast as the first cause; its old wiring deleted in the same change (blast laws pass for every kind of thing).
3. Fire. 4. Water. 5. Weather, wind and lava. 6. Shaking and touch. (Each: its laws pass; old path gone.)
7. The builder's prompt narrowed to describing (a new build sets no physics or guessed heights).
8. Three-dimensional water.

Space joins in phase 2 (register and fields) and its laws are part of phase 1.

## Costs and limits

- Some saved scenes need rebuilding. Few new features meanwhile; only crashes are fixed in the old wiring.
- It is an approximation, more so on a phone; speed is measured at each phase.
- No engine makes every prompt work. The promise is the laws, for what the engine knows.
- Approval changes SPEC-003, ADR-0193 and the builder's prompt; phase 2 writes the ADR.

## Built (2026-12-30)

- The field and its readers (ADR-0215). A cause is written once; the old calls from `strike.ts` and from the city to its people are gone.
- Blast; fire (grass and woods, houses of a city or of a page, loose things; rain, water and no air stop it); floods (city, land, page houses); lava;
  shaking from `city.sway` (houses, land trees, loose things, the living).
- The living run from a blast, a fire, lava, a quake and water that has broken out hard enough to knock a house down (a shallow slow flood does not
  send them running; surf does not either), and are lost where the harm is great.
- Snow melts where heat struck or a fire burns. A water level asked for under all the ground is taken as a depth (the dam with no water).
- The builder's prompt says causes reach everything by themselves, no longer asks a page to harm a city for a blast or fire, and says a level under
  the ground is a depth.
- Phase 1, in part: law tests in `frontend/src/__TESTS__/lab/field/field.test.ts`, `events/ruin.test.ts`, `water/washaway.test.ts` and
  `sky/weather.test.ts`. They are not one table of every cause against every kind.

## Decided

Page-chosen cameras are left alone (owner, 2026-12-31): the saved river scene opens low among trees, as the page places it, and nothing lifts a view
over tree tops.

## Phase 8 trial: water in three dimensions (2026-12-30, not built)

A position-based particle fluid (2 substeps, 3 iterations, 5 cm spacing) in a box with a slab that has a hole, timed in Node 24 on a 16-core desktop,
one thread. Budget set before measuring: 4 ms of CPU for a 1/60 s frame.

| Particles | Water | ms per frame |
|---|---|---|
| 500 | 63 l | 1.2 |
| 1 000 | 125 l | 3.7 |
| 2 000 | 250 l | 9.4 |
| 4 000 | 500 l | 24.5 |
| 8 000 | 1 000 l | 57.9 |

It was unoptimised single-threaded JavaScript, so this is a first figure and no hard limit. It misses the budget from 2 000 particles: a bucket or two, not a flooded room, and a phone is slower again. Nothing of it is in the code or the prompt. **Decided (owner, 2026-12-30): dropped.** Water stays one depth per place, and is made to look and behave
as well as it can at the same cost.

## The water's look (2026-12-30, instead of phase 8)

In the water's shader only: shallow clean water shows its bed; a thin muddy sheet shows the ground, deeper flood water covers it as before; the wet
ground is drawn under a water edge too thin to see, so there is less of a bare strip; soil is worked out only where there is any. Timed on the
desktop's AMD graphics (one flood scene at the same moment, old and new alternately, 5 runs each, 600 renders a run): median 3.02 ms before,
2.76 ms after. More foam on fast water was tried and taken out: it turned a flood into speckles.

## Built after the owner's scenes were looked at (2026-12-30)

- A city on a page's own ground that a land would bury stands on the floor of it, and builds no house where the land climbs (`city/perch.ts`). The saved
  dam's village was 6.9 under the valley floor: only its roofs showed, and an earlier note here that the flood reached the village was wrong.
- A scene opens over a ridge that stands before what it looks at (the dam opened on a hillside).
- A flood is silted by the land's metre where the scene names no other (the saved tsunami's flood was as clear as the sea); a beach stays sand under
  surf; a lake on land ends with its square; a film on stained ground is lifted clear of it.
- A page's house behind a wall or a hill is shielded from a blast, farther than a third of what the blast wrecks (`events/shelter.ts`).
- Rain stands in the hollows of a land (`sky/hollows.ts`).
- One scene with every kind of thing meets a blast, a fire, a flood and a quake (`__TESTS__/lab/field/engine.test.ts`).

## Cost (desktop graphics chip, milliseconds of script per frame, branch against `main`)

Tsunami 3.57 against 3.49; with the processor slowed four times at phone size 9.0 against 8.6. Forest fire and bomb match within 6%. The dam costs 3.6
against 2.0, but `main`'s dam has an empty lake, so there is no water to work out there. Plain restarts do not grow the GPU's objects; each break of
the dam adds the 16 rocks its page makes itself.

## Built to finish it (2026-12-31)

- A hill or a wall shields everything behind it from a blast: houses of a city or a page, cars, trees, the ground, loose things, land plants and the
  living (`field/shelter.ts`). An `fx.world` blast reaches a city through the field alone, at the height it goes off.
- Space: what strikes a world leaves a crater by its size and speed (`space/impacts.ts`); open water with no air boils away (`field/air.ts`); an
  `fx.space` scene with a star and no sky has no air.
- Rain runs off a land's slopes in streams down its folds (`sky/hollows.ts` `drainage`).
- A harmed house shows no lit windows; a burnt tree's crown is thin.
- A table of causes against kinds, and of shielding, in `__TESTS__/lab/field/engine.test.ts`. It found loose things falling for ever beside a city that
  lays no ground on a page's land (`physics/world.ts`, fixed).
- The Lab's browser specs draw with the graphics chip where there is one (`e2e/support/labBrowser.ts`): 687 s to 147 s on a 16-core desktop.

## Cost of the finishing work (2026-12-31, against d76adf5f, desktop graphics chip, script per frame in ms)

15 s from the event, runs alternating, three or four each. "Phone" is a 390 px screen with the processor slowed four times.

| Scene | Size | Median | 95th percentile |
|---|---|---|---|
| Saved blast scene | desktop | 7.7 to 7.8, as before | 10.5, was 10.1 |
| Saved blast scene | phone | 21, was 20.5 | 31.8, was 30.5 (36.6 before the shelter answers were kept by number) |
| Rain on a mountain land | both | 0.6, as before | as before |

The map that rain runs along is worked out once: about 40 ms in Node on the desktop, so a phone may hitch once, for some 0.2 s, as the scene opens.

## Laws over generated scenes (2026-12-31)

**Why faults came back after the one engine.** Four causes, each found under several of the owner's reports: the *order* of a page's calls changed the result (a town built after the water stood in the sea); rules were in
*units* and not in metres or proportions (a wave broke white in one scene and never in a larger one); each part was right up to its *edge* and nobody owned what lay beyond it (the flood ended in a wall); and nothing checked
a scene that had not been looked at.

**The way of working.** A reported fault first becomes a law in `frontend/src/__TESTS__/lab/laws/`, over scenes made up from what a page may ask for (form, seed, size, water, town, order); then the engine is mended until
the law holds for all of them; no number is tuned to one picture. As in the generators and water of games: rules by invariants with the bad seeds kept, breaking by proportion, sites by slope and water.

- `town.test.ts`: dry ground of its own height, nothing of it hangs, the same in either order (8 forms, 4 seeds each).
- `water.test.ts`: the same at another scale and grid; a wave has a face and breaks; a dam's lake is level and held, then runs its valley.
- `edge.test.ts`: no step where the water's square ends (12 scenes).

**Looked at in the browser:** all 11 forms, 9 climates and 5 places, a coast city in rain with a wave, storm, blizzard and dust: no errors, 60 pictures a second on the desktop chip; seven of them at phone size, the same. Script for
the water per frame, before and after: a wave 6.0 to 3.0 ms, at phone size 4.5 to 2.5, a dam 6.1 to 3.5 (Node on the desktop, three runs each, the same within 0.1).

## The known limits taken away (2027-01-01)

What the handoff listed as known limits, and what a second sweep found beside it; the contract is SPEC-003 2.205. Each is a rule of the engine with a test where it can be told without a picture. Looked at in the browser: 29 pages on the desktop
chip (60 pictures a second, no errors, before the last three changes: opening view, light of the moon's ground, fire front) and nine at phone size (59 to 60); with the processor slowed four times a volcano, a tsunami, a flood, a snowed-in town and a forest fire kept 60.

## Remaining Work

0. Laws still without a test: how high a flood may run up, that water is neither made nor lost beside its edges, the extent of the water, and the looks (smoke, sky, relief), which were judged by eye.

1. A look on a real phone and in Safari, and a build by a real model with the new prompt. Only the owner can.
2. Known limits of 2.206 (contract: SPEC-003 2.206; laws `laws/spread.test.ts`, `laws/roads.test.ts`, `physics/real.test.ts`): see [the handoff](lab-owner-fixes-handoff-2026-12-31.md). Seen in pictures and left: a small patch of sea colour on a steep bank of the
   tsunami scene after its wave.
3. Older reports, not built: a camera can enter a building, flames look small from far off, a meteor ruin is dim, snow has no depth on roofs.
4. `stage.onPress` and grabbing and throwing: ask first.
