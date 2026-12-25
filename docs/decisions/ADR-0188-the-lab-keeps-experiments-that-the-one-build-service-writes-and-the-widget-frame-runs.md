---
id: ADR-0188
title: The Lab keeps experiments that the one build service writes and the widget frame runs
status: proposed
date: 2026-12-25
subsystems: [admin-ui, mcp]
supersedes:
superseded_by:
---

# ADR-0188: The Lab keeps experiments that the one build service writes and the widget frame runs

## Context
The owner asked (2026-12-25) for an area to make 3D visuals, simulations and experiments, kept "like assistant history until we delete", on its own dashboard tab, with one engine for scripts, widgets and 3D.
Scripts and widgets already share `core/scriptbuild`. The first plan made an experiment a workspace folder plus a chat, which needed the frame to run code from a file; ADR-0159 has no route that takes code.

## Decision
1. **An experiment is a third kind of build** (`experiment`, beside script and widget). The one `scriptbuild.Service` of the process writes all three, one at a time, with the same lane, retries, check and repair.
   A change is a new build over the version it starts from.
2. **The Lab is core** (`core/lab`), not a stack: it keeps experiments and follows their builds. A stack would need the build service, a store and the frame through ports for no gain.
3. **An experiment is kept until the owner deletes it.** It is saved when its build is accepted; a failed or interrupted one stays. Nothing expires and there is no limit on how many. Each keeps its last 30 versions.
   It lives in `lab/<id>/` in the data folder, outside every workspace, so no agent can read or change it. Clear runtime data leaves it; a factory reset removes it.
4. **The frame may be handed a library** (amends ADR-0159): one fixed copy of three.js and a small stage helper, from the UI's own files and never from an answer of the API. The frame's policy does not change.
   A widget is handed none.
5. **The frame runs only a version a build finished.** No route takes code.
6. **An error goes back to the model only when the owner presses Fix it**, as its kind and the line of the experiment's own code (ADR-0160).
7. **The tab is a full-page board** (ADR-0089). A saved layout gets it once: the layout remembers which boards were introduced, so one that is removed stays removed.

**Amended the same day**, after the owner found the first pictures poor and asked for detail, physics, code and no playing by itself:

8. **The library has three parts** (`scene`, `effects`, `code`), each a chunk of its own; the frame is handed only those the experiment's code names. *Effects* are a sky, water that flows by the shallow water rules, smoke, fire, spray,
   sparks, noise and textures. *Code* is an editor with Start and Stop and a terminal that can be hidden. The code it runs is JavaScript in the same closed frame, so it needs no new route and no new right.
9. **The builder is told to follow the request to the letter and to aim for high quality where it says nothing.** An experiment has 131,072 tokens, thinking included, and 96 KB of code; being asked again never makes the request smaller.
10. **Nothing plays by itself.** An opened or finished experiment is a cover with Play; before the press neither the library nor the code is loaded into the frame.
11. **The stage has switches on the picture**: move the view, axes, grid, wireframe, shadows, reset. It respects a camera that the page placed, and gives a slow computer fewer pixels, unless that does not help.

## Consequences
- One build at a time holds across the Lab, widgets and scripts: while one runs, another is refused and says so.
- A version is one page that works in the browser. Python, long runs and result files are not part of this.
- three.js is in two bundles of the UI, one version from one package: the chat's canvas scenes (ADR-0127) load it in the page, and the frame gets it as text (about 780 KB for the scene, 69 KB for the effects, 4 KB for the code pad), only when an experiment that names it is played.
- A stage draws only while something may have changed. A page may move its scene without telling the stage, so the library wraps the frame's timers, `requestAnimationFrame` and input events to notice, and draws a still stage once a second for what it cannot notice.
- A canvas scene stays data that our own code draws (ADR-0125). It does not go through the build service.

## Alternatives considered
- **A folder and a chat for each experiment**: the frame would run any file an agent wrote, and a list would span two stores.
- **A new stack**: see 2.
- **No library**: with 8,192 tokens a cloud model finished 3 of 12 pages by hand, 4 with three.js and 7 with the stage. A small local model put its canvas outside the page with three.js alone.
- **The stage without three.js**: a request the helper does not foresee would have no way out.
- **No thinking, for speed** (2026-12-25): five pages in 37 s instead of minutes, but poor or broken ones. Thinking stays on.
- **Rules without ready effects**: the same model wrote crude water and smoke by hand, or ran out of room trying.

## Links
- Plan and eval: `docs/PLANS/cross-cutting/lab-experiments.md`; amends ADR-0159; `backend/internal/core/lab/`
