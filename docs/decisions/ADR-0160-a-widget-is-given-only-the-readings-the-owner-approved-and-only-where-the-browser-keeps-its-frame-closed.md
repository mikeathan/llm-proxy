---
id: ADR-0160
title: A widget is given only the readings the owner approved, and only where the browser keeps its frame closed
status: accepted
date: 2026-12-22
subsystems: [admin-ui, mcp]
supersedes:
superseded_by:
---

# ADR-0160: A widget is given only the readings the owner approved, and only where the browser keeps its frame closed

## Context
ADR-0159 gave widgets no data, so "a gauge of my memory" had no answer. The owner asked (2026-12-22) how a widget could read their data and stay secure, agreed to the
design below, and asked for it in the same pull request. A widget is code a model wrote, and what the owner asks a model may carry text from elsewhere, so a widget is taken to
be hostile. A Content-Security-Policy stops its requests but not the lookup of a host it names, and a host name can carry a value.

## Decision
1. **Readings are the panel's pieces.** A widget panel may hold up to 8 `pieces`, each with its own title: a fixed call and a path, checked, read, cached and kept exactly as a
   drawn panel's are. No second way to read anything was built.
2. **The passphrase approves the calls and the code together.** `POST /admin/api/widgets/readings` is a step-up route. The ordinary save (`POST /admin/api/widgets`) refuses
   readings, and refuses new code for a widget that has some: that code would be given what was approved for the old. The card lists the exact calls; trying them is the panel preview
   (step-up).
3. **One way.** The page posts the finished values, by name, after the code and at each refresh (`widget-readings`; the widget hears a `readings` event). No tool, argument, path or error text goes
   in. There is no message by which a widget asks, and none it can press: buttons stay on ordinary panels.
4. **The builder is told names and shapes, never a value** (`ScriptBuildRequest.Readings`, additive; the owner agreed to "names and types"). The chat model drafts the calls as it does for
   `propose_panel`, with the same refusals: a source kept for panels only is refused before it is read (ADR-0146).
5. **Only where the browser keeps the frame closed.** `Connection-Allowlist: ()` closes the lookup, and nothing reports whether a browser knows it, so the page tries it
   (`services/agents/widgetProbe.ts`): an empty page with the header makes one request and one navigation, and so does the same page without it. Only "both refused with it, both made without"
   lets a value in. A blocked, signed-out or slow page is not proof, and gives nothing. Elsewhere the widget runs, each reading is `missing`, and the card says why.
   **The owner may decide otherwise for one widget in one browser** (asked for 2026-12-22, because the owner mainly uses Firefox). Where the check found the frame *open*, and never where it
   could not be made, a saved widget's card offers *Allow my readings in this browser*: off by default, with the exact readings and the risk named, and the passphrase
   (`POST /admin/api/widgets/allow`, a step-up route that stores nothing and refuses code that is no longer the saved one). The browser keeps the choice, for that code and those calls, so a new version or a new
   reading asks again; *Stop* needs no passphrase. The draft card does not offer it.
6. **No press opens a tab, and no page is nested.** Found while testing this: a middle press on a widget's link opened a tab with the value in its address; the browser refused the first load, and
   a reload looked the host up. The shell refuses such presses, those with a modifier key and native dragging before the widget has a script, and a Trusted Types policy, which every string passes before it is markup, lets no nested page
   through, where those listeners would not reach. The widget shares the page with these guards, so they take what they call before it runs, the string and pattern methods the policy
   uses are frozen, and a widget cannot open its document again, which would drop every listener.

This amends ADR-0159, Decision 2 (no data in) and 5 (every widget save is an ordinary write). The rest of it stands.

## Alternatives considered
- **A widget that asks for what it wants** — then the code chooses the calls, which is what the passphrase guards (ADR-0150).
- **Going by the browser's name** — wrong after an update, and with a proxy that drops the header; the page can try the thing itself.
- **Trying only a request** — the policy already refused those; it was navigation that leaked.
- **Values in Firefox and Safari as well, for every widget** — Firefox looks up a `preconnect` host whatever the frame says. The owner's choice for one widget is as far as this goes.
- **Keeping that choice on the server** — it is about one browser, and would have opened the others.
- **One switch for every widget** — the risk depends on what a widget is given.
- **Removing nested frames after they appear** — a widget can hide one in a closed shadow tree.

## Consequences
- A gauge, a dial or a drawing of live values works in Chrome and Edge, over plain `http://` on the local network too. Firefox 161 fails the check (run on the real server), so there it draws without them until the owner allows that widget; Safari has not been run and is expected to do the same.
- **A widget allowed in Firefox can leak what it is given**, by a `preconnect` lookup. The passphrase route guards the press, not the browser's storage: someone at an unlocked, signed-in browser could write the choice there
  by hand, and could as well read the values on the panel.
- `propose_widget` also offers this computer's own numbers (`machine`: CPU, memory and disk use), so readings no longer need a connected service. A temperature does.
- The probe costs two small page loads (about 25 ms) once a page load, and only when a widget with readings is on screen.
- **What is left:** a widget can show a value on the screen, wrongly or in a misleading way, and its owner can copy an address out of it by hand. What the owner types goes no further than the values do.
- An owner who changes a source's read changes what the widget is given under the same name, as for any panel.
- `document.write` and native dragging do not work in a widget; the builder is told.
- Removing the header, the Trusted Types directives or the probe's control page undoes this decision, as does a guard in the shell that looks something up when it runs. So does a message that lets a widget name a call.

## Amendment 2026-12-22: sample values
A draft with readings is shown with values the page makes up (`frontend/src/domain/widgetSamples.ts`), from the kinds and names of its readings only, until the owner asks for their own. The card says they are samples.
They hold nothing of the owner's, so any browser shows them, also one that fails the check in Decision 5; the owner's own values follow that decision as before.

## Links
- `stacks/agents/widgets.go` (`aimReadings`, `storeWidget`), `stacks/agents/panels/panels.go` (`validateWidget`), `backend/internal/core/widgetsource/widgetsource.go`, `backend/internal/transport/http/widgetframe.go`,
  `frontend/src/domain/widgets.ts`, `frontend/src/components/panels/WidgetFrame.vue`, `WidgetAllow.vue`, `frontend/src/composables/panels/useWidgetAllowance.ts`.
- Tests: `stacks/agents/widgets_readings_test.go`, `frontend/e2e/widgets.visual.spec.ts`. Findings: `docs/learnings/admin-ui.md`.
