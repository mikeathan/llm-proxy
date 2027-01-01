---
id: ADR-0222
title: A wide sea in the Lab has finer squares, and waves of any height come in at their own speed
status: proposed
date: 2027-01-01
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0222: A wide sea in the Lab has finer squares, and waves of any height come in at their own speed

## Context
With the false foam gone (ADR-0221), a tsunami came in as a low, wide swell. The front of a wave is at least three squares long, which was about 250 m on a phone in the owner's scene, so a wave under some 60 m could not stand up as a face. The owner agreed (2027-01-01) to finer squares first, and to a
shallow shelf by the shore only if the pictures still ask for it, and never there only because there is water. They also want waves "bigger than usual just for simulation", though not of 1 km. The highest known run-up is 524 m (Lituya Bay, 1958), so waves up to 500 m are what is tested.

Two faults showed with high waves. One came in at the speed of the still sea alone, so that 300 m over 40 m of water took minutes to come. And the outer squares lost water to the ones beside them in each step, which drew a dark crease along the edge of the sea.

## Decision
1. **A wide sea has finer squares**: 192 each way (was 128), and 144 on a phone (was 96). Wide is a sea whose waves cross at most an eighth of such a square in two pictures (`squaresOf`, `frontend/src/lab/water/flow/turns.ts`): that goes by its depth, its size and gravity, and by no kind of scene.
   All other water keeps the squares it had, as does a page that says how many it wants.
2. **Paid for by not working out what cannot be seen.** Calm deep water is passed over in `water/surf.ts`, with the same result to the last digit. Over a wide sea a phone works out the flow in one picture and its look in the next (`turnsOf`), however long its pictures take.
3. **A wave comes in at the speed its own height gives it**, the root of gravity times the depth and the height together (`comesAt`, `water/water.ts`).
4. **The sea outside stands as high as the wave**: the outer squares are filled up again after each step (`refill`).
5. **The spray of a front goes by the time and by the share of the squares**, and not by the number of pictures (`water/frontSpray.ts`).

## Consequences
- Saved experiments get it without being built again. The front of a wave in the owner's scene is a third shorter: about 170 m on a phone, where it was 250 m.
- The water's own work for each picture, on the test PC with a phone's squares, for pictures of 1/60 s and of 1/10 s: a wide sea 2.0 to 2.2 ms before and 1.8 now, and 2.8 before and 2.3 now; a pool and a flood over land no more than before; a coast 600 m wide 2.2 before and 2.1 now, and 2.5 before and 3.0 now. A desktop pays some 2 ms more for a wide sea (3.5 to 5.5 ms) and nothing elsewhere.
- In the owner's scene in a phone's window with the processor slowed 3, 6 and 10 times: 57 to 58, 35 and 12 pictures a second before, and 58, 36 and 13 now. No real phone was measured.
- Waves of 15, 150 and 500 m over 586 m of water, and of 60, 150 and 500 m over 40 m, keep between 0.75 and 1.35 of the height asked for and leave no crease (`__TESTS__/lab/laws/water.test.ts`).
- A wave is now as long as was asked. Before, one that was high for its depth passed the edge too slowly and was longer: 15 m over 60 m of water brings 8% less water than it did. Over a deep sea the change is about 1%.
- Known limit: a height field cannot curl over, so a very high wave is a steep wall that whitens, and no tube.

## Alternatives considered
- **Finer squares for all water**: a pool on a phone took 2.6 times as long, and a flood twice as long, for nothing that was seen.
- **Turns only while pictures come quickly**: a phone that fell behind was given twice the work, and fell farther behind.
- **A shelf first**: in the same scene it made the wave only about a tenth higher and its face half as steep again, and it changes the land of a scene.
- **Keeping the old speed at the edge**: waves far higher than the sea is deep would still take minutes to come.

## Links
- SPEC-003 2.211. Goes on from ADR-0221.
