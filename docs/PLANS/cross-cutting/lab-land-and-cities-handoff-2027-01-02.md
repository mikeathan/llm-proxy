---
title: "Handoff: the Lab, land and cities that look real"
status: partial
created: 2027-01-02
last_updated: 2027-01-02
specs: [SPEC-003]
subsystems: [admin-ui]
---

# Handoff: the Lab, land and cities that look real

**Status:** partial. Slices 1 and 2 (SPEC-003 2.216 and 2.217, ADR-0228 to ADR-0231) are built and in one pull request from branch `worktree-bridge-cse_01LKRSuPeNtpYUivCH5xAsXS` to `main`. Next: detail by what a device can do, then trees and plants (Left, 1 and 2). Start them on a new branch once it is merged.

**Map or made up?** A named place comes from the real map, and a made-up town stands in with a note when there is no map. Houses the map leaves out are added along its streets.

## Built in slice 1

| Fault | Mended in |
|---|---|
| Every park of a made-up city had the same X | `frontend/src/lab/city/parks.ts` |
| Painted roofs, tree discs and a second net of streets among the real houses | `land/soil.ts`, `crowdOf` in `city/perch.ts` |
| Made-up country roads across a real city | `land/settle.ts` |
| Real streets hung over the hills round the city, and its street for a camera lay outside it | `city.ts`, `cutTo` in `city/perch.ts` |
| Near ground one soft noise; soil grain with visible squares on every wall | `looks/grain.ts`, `looks/photos/`, `land/soil.ts`, `city/look.ts` |
| Cliffs drawn out into streaks from near | `land/soil.ts` |
| Fields too large, alike and too yellow | `fieldAt` in `land/soil.ts` |
| Bends of streets stepped like a saw | `asidesOf` in `city/shapes.ts` |
| Bare paved courts in old towns | `yards` in `city/invent.ts` |
| Bands of office windows on cottages | `city/look.ts` |
| Houses without a ridge for one point too many on a wall; one-way streets as wide as two-way ones | `frontend/src/utils/lab/cityTiles.ts` |
| Full road markings on lanes of 4 m; woods like scales from above | `city/streets.ts`, `canopy` in `land/soil.ts` |

## Built in slice 2

| What | Where |
|---|---|
| Real hills under a real city, bridges, houses dug into slopes | `frontend/src/lab/city/hills/` |
| Houses along real streets where the map has none | `frontend/src/utils/lab/cityHomes.ts` |
| A ridge for each wing | `frontend/src/lab/city/homes/wings.ts` |
| Climate by place, `mediterranean` and `boreal` | `frontend/src/utils/lab/cityClimate.ts`, `lab/city/homes/climate.ts`, `lab/land/climates.ts` |
| Real streets and houses out to 4 km | `frontend/src/lab/land/road/field.ts`, `road/plots.ts` |
| Paths, railways, rock, sand | `frontend/src/utils/lab/cityTiles.ts`, `lab/city/streets.ts` |
| Made-up suburbs with dead ends and unlike plots | `frontend/src/lab/city/homes/plot.ts`, `invent.ts` |

Less is drawn only on a phone (`frontend/src/lab/small.ts`, the owner's rule of 2027-01-02: a computer's browser gets the full picture). A narrow picture in a window on a computer counted as a phone's, and no longer does.

## Left, in order

The owner asked for 2 (2027-01-02: "trees and vegetation more realistic distribution") and agreed to a handoff that holds 1. Item 1 goes first: more plants need a budget that fits the device.

### 1. Detail by what a device can do

**Now.** `isSmall()` (`frontend/src/lab/small.ts`) makes one guess, phone or computer, when a scene is made. `paceOf` (`stage/pace.ts`) times the pictures and changes only the number of pixels and how many plants are drawn. Points of the ground, people, rubble, puffs and how far out houses are drawn in full stay as first guessed: a fast phone never gets more, a weak laptop never less.

**To build.**
1. One place that holds the level (low, middle, high, highest) and what each level gives, read by the 20 or so callers of `isSmall()`. The full level is never less than a computer gets today.
2. The first level from the kind of device: finger or mouse, processor cores, memory and graphics chip where the browser tells. Each may be missing. None of it leaves the page.
3. Measured speed moves the level. What can change while a scene runs (distance of full houses, plants, people, puffs, shadows) changes at once; what is built once (points of the ground) with the next start. Up slowly, down quickly, and no swinging: `paceOf` has the rules to take over.
4. The device remembers its level. The frame is closed and keeps nothing, so the page keeps it and hands it in.
5. Low, Auto and High in the view tools, Auto by default.

**Done when** a slowed processor and a software-drawn picture come down by themselves, a fast phone gets more than today, and a computer's picture is the same or better in before and after pictures.

### 2. Trees and plants where they would grow

**Why it looks made up now** (read in the code):

| Seen | Cause |
|---|---|
| Trees in even, random sprinkles, some in each other's crowns | Each place is drawn by itself, with no distance to the next (`plant` in `land/plants.ts`; parks in `city/trees.ts`) |
| The same mix on a summit, by a river and in a field | `climate.plants` gives one share for the whole land; only slope, tree line and snow line are asked |
| No young trees, no old ones, no edge to a wood | Height is an even draw of 0.62 to 1.24, the same inside a wood and alone |
| Bare ground between trunks | One kind of grass tuft, out to 0.75 sizes; no bushes, ferns, reeds or flowers |
| Hedges with no height | They are paint in `fieldAt` (`land/soil.ts`) |
| Streets planted alike | A tree each 13 m with a chance of 0.62 on streets of 11 m or more; one kind for a whole temperate city (`city/trees.ts`) |
| Parks and gardens like each other | One tree for each 160 or 190 square metres, at random |
| Thin woods in a large scene | 7,000 trees for all of the land, 3,600 round a town, 2,200 in a city |

**To build, each a slice of its own with pictures before and after:**
1. **A place suits a plant or not**: height, slope, which way it faces, how wet it is (near a river, lake or in a hollow) and shade, and each kind with what it likes. Birch and pine high up, willow and alder by water, oak and beech on good ground. This is one function that the ground's colour asks too, so that grass, heath and forest floor lie under what grows there.
2. **Distance and groups**: no trunk in another's room, and young trees round old ones. A wood has large trees inside, bushes and small ones at its edge, and clearings.
3. **Under and between**: bushes, ferns, tall grass, reeds on banks, fallen trunks; thick near the camera only.
4. **Where people are**: hedges and field trees on the lines that `fieldAt` paints, orchards in rows, garden trees and hedges on plots (`road/plots.ts`, `city/homes/plot.ts`), one kind of tree to a street at even steps, avenues and groups in parks. A real place keeps the woods, parks and trees its map has; look first whether the map's squares hold single trees or rows.
5. **More in sight for the same work**: plants by squares round the camera, and flat pictures of trees far off (`lab-realism.md`, Land). Needs item 1.

**Keep to:** saved scenes keep what they asked for (`woods`, `outcrops`, `clear`, `trees`), and no tree stands in a street, a house or water; fire, floods, blasts and taps act on each plant (`stands.ts`, `wildfire.ts`, `water/washaway.ts`), so a new plant takes part in all of them or is marked as not solid. In a city use no number more from `random`: go by place, as `kindAt` does. Trees of saved scenes will stand elsewhere; tell the owner before merging.

**How engines do it:** rules of terrain, as in Far Cry 5 (below). Two more to look up before use, named from memory and not checked: placing by density maps on the graphics chip (Horizon Zero Dawn), and young trees giving way to old ones (Lane and Prusinkiewicz 2002).

### 3. What is left of land and cities

1. **Owner: look at saved scenes that name a real place.** Things a page puts at y = 0 away from the middle can be buried by a hill. A rebuild mends one.
2. Country roads near by: real ones have no markings; made-up ones between villages are as before. Villages of `fx.land` have plain walls and roofs.
3. Edges between the kinds of a map (field, houses, wood) are scalloped; people crowd an empty village street; colours some maps give (a blue office block in London) are too strong; the far fields round a desert town are still partly green.
4. Beyond 4 km the painted streets are still a made-up grid.
5. Preparing London takes some 1.5 s on a desktop computer and more on a phone, in the page's own thread.

Less is drawn only on a phone (`frontend/src/lab/small.ts`, the owner's rule of 2027-01-02: a computer's browser gets the full picture). A narrow picture in a window on a computer counted as a phone's, and no longer does.

## What game engines do

| Method | Source | In the Lab |
|---|---|---|
| Kinds of ground go over by the height in their pictures, not by a soft fade | [InnoGames](https://blog.innogames.com/?p=338) | Built, by brightness |
| Hiding that a picture repeats | [Hex tiling, Mikkelsen 2022](https://jcgt.org/published/0011/03/05/paper.pdf) | A cheaper way built: two shifted copies |
| Plants placed by rules of terrain | [Far Cry 5](https://blog.playstation.com/2018/03/22/the-procedural-world-generation-of-far-cry-5/) | In part |
| Blocks cut into plots | [Vanegas 2012](https://www.cs.purdue.edu/cgvlab/papers/aliaga/eg2012.pdf) | Built more simply, plot by plot along each street |
| Streets that follow a field of directions | [Chen 2008](https://www.sci.utah.edu/~chengu/street_sig08/street_project.htm) | Not built: it would lay every saved city anew |
| Outline from a map, roof and height guessed | [Flight Simulator](https://techcrunch.com/2020/08/17/meet-the-startup-that-helped-microsoft-build-the-world-of-flight-simulator) | Built |
| Layout as data, then rules that fill it | [Unreal City Sample](https://dev.epicgames.com/documentation/unreal-engine/city-sample-project-unreal-engine-demonstration) | How the plan of a city works |

## Checks

Run on the final code (2027-01-02): `npm test` passed; `npm run build` passed; the Lab browser specs 159 passed, 17 skipped; `go build ./...`, `go test ./...` and the complexity check passed; the harness check passed. Looked at in pictures: London, Bath, Santorini, a village, made-up towns in three climates, a flood in Bath, and London and a suburb in a window the size of a phone. The ground's shader reads 10 pictures of the 16 a phone has. One picture takes as long as in slice 1, within the spread of the runs: an old town at phone size 5.4 to 5.8 ms against 5.7 to 6.2, a modern city on a wide screen some 0.7 ms more. Plans of modern and old towns are the same as before, house by house, for four seeds each.

Not run: the browser specs outside the Lab, a real phone, a slowed processor, Safari, and the owner's saved scenes.

## Traps

- Streets under 8 m get no pavement and are no main street (`city.ts`, `city/ends.ts`): a first try at narrower one-way streets took theirs away.
- What is laid on the ground has to be looked at from 2 m and from 200 m: a mend of the cliffs from near showed every triangle from farther off.
- A number more from `random` in `invent()` lays every saved city anew.
- A frame's clock stands still while a script runs in it: time frames from the test, not from the page.
- This machine gives a shader 32 pictures, a phone 16: count them before adding one.

First file to open: `frontend/src/lab/small.ts` and `stage/pace.ts` for item 1, `frontend/src/lab/land/plants.ts` and `city/trees.ts` for item 2, `land/use.ts` and `land/road/field.ts` for item 3.
