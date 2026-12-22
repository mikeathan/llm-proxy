---
id: ADR-0124
title: A model draws with fences and files, every canvas becomes an image, and a pinned card keeps a file reference
status: accepted
date: 2026-12-08
subsystems: [admin-ui, agent-loop]
supersedes:
superseded_by:
---

# ADR-0124: A model draws with fences and files, every canvas becomes an image, and a pinned card keeps a file reference

## Context
The owner asked for the workspace file viewer to show SVG and other images, and for the assistant to show what an agent draws (a picture, a Mermaid
diagram, a 3D object), in the answer and, on request, in a dashboard card. What a model writes is untrusted (CONSTITUTION: no `v-html` of model text
outside `renderMarkdown`). The first-request budget for an 8K window had about 10 characters to spare (`TestFirstChatRequest_FitsAnEightKWindow`).

## Decision
1. **Fences and files, no new tool.** A reply holds ```svg, ```mermaid or ```scene blocks (an xml/html fence whose body is an `<svg` counts as svg; entity-escaped tags
   are repaired as `write_file` does); a workspace file ending .svg, .mmd/.mermaid or .scene.json is the same thing. One parser (`utils/canvas/canvasBlocks.ts`) and one
   drawer (`CanvasView`) serve the answer, the file preview and the dashboard card. Only a complete block is drawn; a streaming one stays code.
2. **Every canvas becomes an `<img>`.** SVG text is parsed (a parse error is refused) and drawn from a data address; an SVG in an image runs no script and loads nothing,
   so no sanitizer is needed. Mermaid (`securityLevel: strict`, plain-SVG labels, one render at a time) is turned into the same image. A 3D scene is **JSON data, never code**
   (`parseScene` keeps a fixed set of fields, clamps numbers, bounds the object count) drawn once to a PNG by one shared three.js renderer (one WebGL context for the page); a turn
   button draws another angle. No live context, so no context limit. **Amended by ADR-0127 (2026-12-09): a scene on screen is also drawn live, on a small pool of contexts; this PNG stays the still.** Mermaid and three.js load on first use (their own chunks) and results are cached in a small LRU.
3. **Raster images** are served by `GET .../files/{file...}?raw=1` for a fixed extension table, with `nosniff` and `sandbox` headers, refused before the file is read for any other
   type. The editor never loads an image as text (saving it would overwrite the picture).
4. **A pinned card keeps a reference, not the picture.** `canvas: {kind, title, workspace, path}` on a `canvas-<key>` card; the picture is a file in the chat's workspace
   (`canvases/<key>.<ext>`), so an agent that rewrites the file updates the card. The server bounds the reference (clean relative path ending as the kind says, at most 8 cards).
   Pinning writes the file, then saves the layout (and removes the file if that fails); an open dashboard reads the layout again after a pin.
5. **The prompt costs one line** ("PICTURES. Fenced block: mermaid, svg, or scene (3D JSON objects[{shape,size,position,color}])." — since replaced by placeholders filled from one contract, ADR-0125, after a model read the first form as a bare array, 2026-12-09), made room for by trimming two sentences of the
   General profile. Robustness (aliases such as `type`/`cube`, xml fences) lives in code, not in prompt text.

## Consequences
- Easier: any answer, file or card can show a drawing with no model code ever running; the file viewer shows images.
- Harder / accepted: a 3D scene is static pictures from steps of 45 degrees, not an orbit; drawings sit on white paper whatever the theme; mermaid adds about 665 kB (gz 163 kB) and three.js 525 kB (gz 131 kB) as lazy chunks.
- A reply's canvas is drawn only in answers (not reasoning, not reports). The raw endpoint reads the whole file before its 10 MiB check (acceptable; a streaming read is a later step).

## Alternatives considered
- **A `render_canvas` tool** — a manifest line breaks the 8K size test, and the model can already write a fence.
- **Model-written three.js in a sandboxed iframe** — the largest attack surface for little gain over declarative scenes. (ADR-0159 later runs model code in a closed frame, for widgets only; a drawing in a chat stays an image.)
- **Canvas source inside the dashboard layout** — every move or resize would save up to 130 kB, and any code path that rebuilt a placement would drop it.
- **Live three.js per scene** — browsers allow about 16 WebGL contexts and chat history plus cards exceeds that.

## Links
- SPEC-003 2.113; learnings `docs/learnings/admin-ui.md` and `agent-loop.md`; `e2e/assistant-canvas.visual.spec.ts`.
