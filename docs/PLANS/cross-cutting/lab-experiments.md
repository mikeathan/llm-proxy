---
status: active
date: 2026-12-25
last_reviewed: 2026-12-25
related_specs: [SPEC-001, SPEC-003, SPEC-008]
constitution_references: [II.3, III.3, IV.6]
related_plans: [widget-builds-any-model-handoff-2026-12-23, feature-builder-plugins]
evidence: Owner, 2026-12-25 - "experiment area where user can experiment with various things. eg make 3d visuals, experiments, simulations"; cloud models too; "start with visual and some" computation; "when we create them they are stored like assistant history until we delete". Eval of the same day, below. Same day: yes to E1 to E5, "make it unified the engine", "the lab should have it own dashboard tab".
---

# Lab: a place to make 3D visuals, simulations and other experiments

**Status:** active. L0, L1 (#545) and L1b (#546) are merged and running. L1c (the player, the progress of a build, ready surfaces and the CAD switches) is merged (#547). L1d (a lean page on a phone) is merged (#549). L1e (categories, and inputs that keep their values, 2026-12-26) is built on the branch `lab-categories`. The owner said yes to E1 to E5 on 2026-12-25. The design is ADR-0188; it changed after that yes, see below.

## Shape
- **One engine.** An experiment is the third kind of build in `backend/internal/core/scriptbuild`, beside a script and a widget. One service of the process writes all three.
- **Core, not a stack** (`backend/internal/core/lab`), and **not the plugin tier** of `feature-builder-plugins.md`: an experiment adds no tool or feature to the service.
- **Its own dashboard tab**, a full page (ADR-0089).

**What changed after the owner's yes.** The plan they agreed to made an experiment a folder in a workspace plus a chat. With one engine it is a list of requests and versions instead. So E2 is narrower (the frame runs only what a
build finished, never a file), E3 waits until there are result files (L4), and for E5 the chat that goes with an experiment is its list of requests.

## The list of experiments
- **Kept until deleted.** Saved when its build is accepted, also when the build fails or the service restarts. Nothing expires and no count limit removes one. Each keeps its last 30 versions.
- **The list:** Pinned, Today, Yesterday, This week, Older, with search, rename, pin, delete and delete all. A row says when it is building or failed.
- **Opening one** brings back its requests, its versions and the last one that was finished.
- **Delete** asks first, stops a live build, then removes everything of it.

| What | Where |
|---|---|
| Title, pin, dates, model, and each version's request and state | `lab/<id>/experiment.json` in the data folder |
| The code of a finished version | `lab/<id>/v<n>.html` beside it, read only when it is opened |

## What the eval showed (2026-12-25)
Four requests (globe, cube, orbits, falling balls), three tries each, in a copy of the real frame page and policy, judged by eye. *By hand*: today's builder prompt. *three.js*: the library handed to the frame. *Stage*: three.js
plus a small helper (camera, light, loop, pause, framing). Cloud model: DeepSeek v4.1 Flash. Local: MiniCPM5, stopped in its third round; its numbers are in `docs/learnings/mcp.md`.

- **The frame can take a library and stay offline.** The page hands it over as text before the widget's code; the policy is unchanged. 752 KB, 195 KB compressed. The shell needs one more line.
- **Less to write means more finished pages.** With 8,192 tokens, whole pages at the first try: stage 7 of 12, three.js 4, by hand 3. The rest ran out while thinking. With 32,768, 18 of 19 of the cases run again came back whole.
- **The helper does not make geometry right.** All three stage globes have half their meridians; three.js alone got 3 of 3. Those three.js globes also had the larger limit, so this is not a clean comparison.
- **three.js does not read the frame's colours.** `rgb(255 106 61)` (spaces) becomes white with only a console warning, so theme-coloured drawings vanished: 0 of 3 stage cubes could be seen. With the colour turned into hex by the
  browser first, the same widgets, unchanged, showed 3 of 3.
- **"It runs and moves" is not "it is right".** The half globes passed every automatic check, and were first read as good from the pictures.

Limits: one cloud model, three tries, software rendering, a white page behind the frame, no automatic repair.

## Better pictures (L1b, 2026-12-25)
The owner tried four requests and found every picture crude. The cause was ours: a prompt that asked for short pages, too little room, a second question that asked for less, and a stage without shadows or reflections that overwrote the page's camera.
Now the builder is told to follow the request to the letter, has 131,072 tokens and ready effects, and a stage with the chat scenes' light. The owner also asked for Play before anything runs, switches on the picture, and code with an editor and a terminal.

The same requests again, with thinking on, on this computer's graphics card: all 14 pages asked for with 131,072 tokens finished, the longest in 8.5 minutes, and ran at 60 pictures a second. Limits: one cloud model, a few tries each, judged by eye from still pictures, sliders not tried.

## Phases
| Phase | What | Accept |
|---|---|---|
| L0 | Finish the eval with the local model | A line in `docs/learnings/mcp.md` |
| L1 | Experiments: create, change, fix, list, versions, delete; the frame with three.js and the stage; the tab | Create, reload, restart the service: it is there. Delete: nothing is left. The attacks in `frontend/e2e/widgets.visual.spec.ts` still fail |
| L1b | Better pictures, Play, switches on the picture, effects, code | The owner's four requests look right to the owner |
| L1c | A player (timeline, speeds), the first picture standing still, progress of a build with its code in a terminal, ready surfaces and rounded boxes for detail, CAD switches (views, section, edges, X-ray, measure) | The owner's bomb plays, goes to 0:14 and back to 0:04 |
| L1d | A lean page on a phone: the log closed until opened, one row of icons for zoom, pan, views and tools, a player of one line and one row (ADR-0188, 18 to 20) | The owner finds it lean on their phone |
| L1e | Categories (Auto, Scene, Explain, Code) with their own rules and examples, a filter of the list, inputs that keep their values at Start again and are seen while the picture stands still; better water; cities, real by name or invented (ADR-0192); low poly for any scene (ADR-0188, 21 to 27) | Waves in a house are seen; a scene is as rich as before |
| L2 | The model sees more: how it looks, then a picture, at the owner's press | A half-drawn shape is mended from one press; nothing is sent without it |
| L3 | Computation: a long Python run with progress, stop and limits; its result file feeds the page | A five-minute simulation ends, or stops at a press, and is drawn. In Firefox a frame can leak what it is given (ADR-0160), so say so there |
| L4 | Add to dashboard, export, and side tools as experiments ask for them | The copy goes on working after its experiment is deleted |

A picture needs new work: a message to a model is text only (`backend/models/llm_messages.go:31`).

## Decisions (owner, 2026-12-25)
| # | Question | Answer |
|---|---|---|
| E1 | May the frame be handed a library of ours? | Yes: one fixed copy, shipped with the service |
| E2 | May the frame run an experiment's page? | Yes, when the owner opens it. Built narrower: only a finished build |
| E3 | May the page be given the experiment's own result files? | Yes, small ones. Nothing makes any yet |
| E4 | What may go back to the model by itself? | Nothing: the owner's press only |
| E5 | Does deleting an experiment delete its history? | Yes, after a question that says so |

## Remaining Work
L1 was tried on a separate copy of the service (own data folder and port) in Chrome at desktop and phone width: create, reload while it builds, restart, change, fix, stop, try again, older version, rename, pin, delete, delete all, and the tab on a layout
saved before the Lab. A cloud model built the eight examples through it: seven looked right at the first try, in one picture each. Not tried: Firefox, Safari, a real phone, their sliders, and the final prompt with a local model.

1. **The owner:** try L1e; read ADR-0188 with its amendments and make it `accepted`; say whether the thinking may be shown too (the code is, since 2026-12-25).
2. **L2, the model sees more: built 2026-12-27** (ADR-0206, [`lab-improvements.md`](lab-improvements.md)); not tried with a real model. Before that: Start at `frontend/src/components/panels/WidgetFrame.vue` (`look`), which measures a widget's drawing and is not switched on in `components/lab/LabFrame.vue`. A picture needs a message that can hold one. A blank canvas, as the
   waves example had, is the first case.
3. **L3, Python runs**, then **L4**. Both need their own design first; L3 changes what "none of your data" means for the frame (ADR-0160).
