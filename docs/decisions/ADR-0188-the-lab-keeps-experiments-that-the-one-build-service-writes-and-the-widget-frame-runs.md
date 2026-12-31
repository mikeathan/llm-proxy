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

**Amended again the same day**, after the owner's first long build: two sets of the same buttons, a wish for a timeline and speeds, and the first picture in the place of the cover:

12. **An experiment opens on its first picture and stands still** (replaces the cover of 10). Its library and code are loaded and run when it is opened, up to that picture; time passes only after Play, or after a press on one of the page's own buttons.
13. **The frame's time is one clock of ours** (`frontend/src/lab/page/clock.ts`), the first part of the library to run. The page's `requestAnimationFrame`, timers, `performance.now` and `Date.now` follow it, so any page can be stopped, slowed and hurried whatever the model wrote.
    It never runs backwards: an earlier place is a fresh start and a hurry there. The frame tells the page a number of seconds and yes or no, nothing else.
14. **The player is ours, not the model's.** The builder is told to write no Pause, Start again or speed. In older pages those buttons are found by their words and hidden.
15. **The switches on the picture are a small set of drawing tools** (extends 11): standard views, a flat view, edges, X-ray, a section and measuring (`frontend/src/lab/looks/inspect.ts`). They work on any scene, also older ones, and each undoes what it did. Edges, X-ray and Section act on solids; smoke, fire and shapes with a shader of their own stay as they are.
    Solids are cut open, not capped, and shapes drawn by a shader of the page's own are not cut.
16. **Surfaces are worked out in the frame** (`frontend/src/lab/looks/surfaces.ts`), since it can load no picture: colour, relief and roughness from one description, shared between materials.
17. **The code of an experiment may be read while it is written** (the owner's word, 2026-12-25), in a terminal that is a strip of three lines under the picture until it is expanded. ADR-0152 allows counts only for a script, whose model has seen
    the shape of the owner's data; an experiment is written from the request alone. Only the reply is told, never the thinking, as text and only while the build runs. The build service holds it, so a page that is opened again goes on where it was.

**Amended 2026-12-26**, after the owner used it on a phone and asked for a lean page with everything still at hand:

18. **The log of a build is not on the page until it is opened** (replaces the strip of three lines in 17). One line above the picture says the step, the time, how much was written and how fast, with a button for the log and one to stop. Its words are the Lab's own (`LAB_STAGES`): an experiment gets a static check and is never run on the server, unlike a script.
19. **The tools on the picture are one row of icons behind one button** (replaces the set of 11 and 15): zoom in, zoom out, Pan, Reset view, and two lists, Views (3D, Top, Front, Side, Flat) and Tools (Edges, X-ray, Grid with the axes, Section, Measure, which also says the size of all of it).
    Move, Wireframe and Shadows are gone; the builder's prompt names what is there, so a page may offer the others itself when asked.
20. **The player is a timeline over the whole width with one row under it.** A simulation has no end, so the line has a scale of times and names no length.

**Amended again 2026-12-26**, after a request for waves inside a house came out as a detailed 3D house in which the waves could hardly be seen:

21. **An experiment has a purpose: scene, explain or code** (`models.LabPurpose`), the owner's choice or, on Auto, the model's. It is split by what the page is for and not by 2D or 3D. The engine, the frame and the library are the same for all;
    only the rules in the builder's prompt differ (`widgetsource/purpose.go`), and a scene keeps the ones it had (9). An explanation is flat unless its depth is what is explained, its setting is thin lines, and it brings two to five inputs of its own.
22. **The purpose belongs to the experiment, not to a version**: a change, a fix and a retry follow it, and the owner may set another for the next build. Auto shows no category, because what the model chose is not told.
23. **A page says how it starts again** (`onRestart`), so Start again and an earlier place on the timeline keep what was set on its inputs (extends 13). Nothing the owner set leaves the frame. A page without it is made afresh, as before.
24. **An input that is moved while the picture stands still is seen at once**: the stage's steps get one of a millionth of a second.
25. **Water carries what makes it look like water** (extends 8): foam that goes along with the flow, mud taken up over dry land, and a long wave whose back may be longer than its front, seen on its way in from the open sea (`frontend/src/lab/water/surf.ts`).
    Houses and walls are solid to it when the page says so (`sea.block`). It is still a height for each place, so a wave breaks into foam and does not curl over.
26. **A city is a part of the library** (`city`, ADR-0192), handed to an experiment that calls `fx.city`.
27. **Any scene can be seen in low poly** (owner, 2026-12-26): Normal and Low poly stand under Tools (extends 19). The library draws stand-ins with few, flat faces for the one picture (`frontend/src/lab/looks/lowPoly.ts`), so the page's own shapes stay as they are. Water, smoke and other shaders do not change.
    A request that says low or high poly fixes the look (`poly` of `stage3d`), and then there is no switch.
28. **An experiment may take 30 seconds to start, a widget 10.** A scene is built in one go before its first picture, which is many times slower in a browser that runs scripts without its optimiser. It is still taken away at the limit, or a page whose
    code never returns would go on.
29. **The parts of the library know each other through the scene** (`LabSceneShares`, kept on `scene.userData`), since each is built apart: the water says what it is like at a place, and the city how long a metre is. So cars stall, float and drift by themselves,
    and a model writes nothing for them. Houses stay the page's to harm: only it knows what the flood is to do to them.
30. **The player stays in view on a phone too** (owner, 2026-12-26; extends 20), right above the menu: a picture there fills the screen and takes every touch, so nobody could scroll past it to Play. A second Play on the picture was not taken: it covers the scene and
    doubles a control. Opening on the full screen was not taken: an iPhone has none.
31. **An open experiment has a phone's whole screen** (owner, 2026-12-26: "more canvas space but also being able to play"; amends 20 and 30), by the same means as Around me's map: no bottom tabs, no margins, and the player in one row without its scale of times.
    While the page itself is zoomed in, the player goes with the part that is seen. Not taken: forbidding that zoom, which some need to read.
32. **Things obey one physics, and the weather is ours** (owner, 2026-12-26): `fx.world` and `fx.weather`, decided in ADR-0193. The engine is a part of the frame's library that only a page naming `fx.world` is handed; a request for only a scene comes without it.
33. **The camera has ways of its own** (`stage.fly`, `stage.follow`; `frontend/src/lab/camera/flight.ts`): a model that moves it step by step takes it in a straight line over the top of the subject, where the picture spins round, and fights the owner's hand. The helpers go round the subject and let go when it is turned.
34. **Nothing a page does later may hold up the picture for what could be done before it** (owner, 2026-12-26: a meteor whose "animation seems to stop and rewind"): hidden things are drawn once, unseen, before the opening (`warm.ts`), and the number of lights stays the same when one is hidden (`lights.ts`). It costs one more picture at the start, and only where something is hidden.
35. **Code draws by two names of the code pad** (owner, 2026-12-27: text only, or "2d output that can update when I tweak the function variables"; `frontend/src/lab/codepad.ts`): `picture` and `slider`. Moving a slider runs the program again from the top with the new value, so the shown code stays the whole program. The builder is told that a result in words needs neither.
36. **Code has a limit for thinking, scenes have none** (`codeThinking`, `backend/internal/core/scriptbuild/widget.go`): at 60,000 characters with nothing written the question is put once more, told to be brief and without the limit. Scenes have come out well after 263,000.
37. **Tokens are counted for each version and summed when the list is read** (`models.BuildUse`, `backend/internal/core/lab/totals.go`): the provider's own count, or one worked out from the characters and marked so, as a stopped call gets none. The sums cover the experiments that are kept; the whole service's use by model stays with Models.
38. **A mesh does what its thing does** (`lend`, `frontend/src/lab/physics/world.ts`): models keep the mesh and call `mesh.force(...)`, which stopped a page before its lightning was set up. A rule in the prompt was not taken, as it would not mend saved pages. A name three.js already has is never replaced.

**Amended 2026-12-27**, with the owner's yes to both decisions of `docs/PLANS/cross-cutting/lab-improvements.md`:

39. **The page is told the inputs of an experiment and lays them out** (ADR-0200; the alternative turned down under 23 was about setting them in a fresh frame, and stays turned down).
40. **An experiment has its picture in the list, can be saved as one and compared with another version, and is shown to the model at the owner's press** (ADR-0206).
41. **On the full screen an experiment has the real width of the screen**, its picture the height that is left.
42. **The camera, the flat stage, space, beams and lightning, the check of names and changes as edits** have records of their own: ADR-0199, ADR-0201 to ADR-0205.

43. **Two faces on one plane are settled by the stage** (`frontend/src/lab/stage/ties.ts`; owner, 2026-12-27: the side of a ship flickered). A page is written without seeing its picture, so a rule in the prompt was not taken: it would not mend saved pages.
    Within one object (a top-level group, or the meshes put straight in the scene), each material is drawn a few steps of the depth buffer nearer than the one added before it, up to eight. Faces of one material on one plane are not told apart, nor are faces of two objects. Water, lava and roads of the library are set further forward than that.
44. **The words of an experiment stand under its controls** (`frontend/src/lab/page/notes.ts`; owner, 2026-12-27: they pushed the controls out of sight). The frame hands over the long paragraphs without an id, where there is a picture, as text that the page bounds; what the page would not show in full (more than six, or one over 1500 characters) stays in the frame. Only the page sees its window, so it also says how high the picture may be (`frontend/src/composables/lab/usePictureMost.ts`); a height worked out in the frame from the screen's was wrong on a phone with browser bars.
45. **The tools on the picture are one button, then three kinds** (owner, 2026-12-27; replaces 19 and the Normal and Low poly of 27): Move, Views and Inspect. Edges (too faint to see), the grid (under the water) and the flat view (as Top) are gone; Wireframe is back.

## Consequences
- Opening an experiment now runs its code before any press. The frame is as closed as before; one whose code never returns is taken away by the frame's own start limit where the browser runs the frame apart from the page.
- A page that uses chance does not come back exactly the same after going to an earlier place.
- One build at a time holds across the Lab, widgets and scripts: while one runs, another is refused and says so.
- A version is one page that works in the browser. Python, long runs and result files are not part of this.
- three.js is in two bundles of the UI, one version from one package: the chat's canvas scenes (ADR-0127) load it in the page, and the frame gets it as text (about 780 KB for the scene, some 80 KB for the effects, 4 KB for the code pad), only when an experiment that names it is played.
- A stage draws only while something may have changed. A page may move its scene without telling the stage, so the library wraps the frame's timers, `requestAnimationFrame` and input events to notice, and draws a still stage once a second for what it cannot notice.
- A canvas scene stays data that our own code draws (ADR-0125). It does not go through the build service.

## Alternatives considered
- **An explanation as a dashboard widget** (21): it is the same frame, but with half the room for code, no versions, no player and no library.
- **Softer rules for all** (21): the rules for quality were written because scenes came out crude.
- **Telling the page the values of the inputs, to set them in a fresh frame** (23): the frame would say more than time and yes or no.
- **A player that asks each page to pause** (12 to 14): only pages written for it would obey, and none of those that exist.
- **Keeping pictures of the past to go back to**: exact, but a second of a scene is tens of megabytes, and it could not be turned or changed.
- **A folder and a chat for each experiment**: the frame would run any file an agent wrote, and a list would span two stores.
- **A new stack**: see 2.
- **No library**: with 8,192 tokens a cloud model finished 3 of 12 pages by hand, 4 with three.js and 7 with the stage. A small local model put its canvas outside the page with three.js alone.
- **The stage without three.js**: a request the helper does not foresee would have no way out.
- **No thinking, for speed** (2026-12-25): five pages in 37 s instead of minutes, but poor or broken ones. Thinking stays on.
- **Rules without ready effects**: the same model wrote crude water and smoke by hand, or ran out of room trying.

## Links
- Plan and eval: `docs/PLANS/cross-cutting/lab-experiments.md`; amends ADR-0159; `backend/internal/core/lab/`
