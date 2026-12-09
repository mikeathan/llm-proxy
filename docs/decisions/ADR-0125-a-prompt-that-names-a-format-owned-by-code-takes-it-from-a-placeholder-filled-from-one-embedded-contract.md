---
id: ADR-0125
title: A prompt that names a format owned by code takes it from a placeholder filled from one embedded contract
status: accepted
date: 2026-12-09
subsystems: [admin-ui, agent-loop]
supersedes:
superseded_by:
---

# ADR-0125: A prompt that names a format owned by code takes it from a placeholder filled from one embedded contract

## Context
The General profile taught the model the 3D scene format as a hand-written line ("3D JSON objects[{shape,size,position,color}]") while the parser lived in the frontend. Nothing linked them. A model read the line as a bare array, wrote one, and the canvas refused it ("A scene needs an \"objects\" list", vertex, conversation conv_20261209061218). The prompt also never listed the shapes, so an unknown word refused the whole scene. See the learnings ledger (admin-ui, 2026-12-09) and pitfall 88.

## Decision
We will keep a format that a prompt and code both own in one contract file next to the prompts, `prompts/scene_contract.json` (list key, fields, shapes, aliases). A built-in profile writes `{{scene_format}}` and `{{scene_shapes}}`; `prompts.RenderPlaceholders` fills them when the catalog loads the profile. The frontend's `scenePrompt.test.ts` reads the same file and fails when the canvas's shapes or aliases differ, or when the profile stops using the placeholders. Go tests fail on an unfilled placeholder and on a shape the prompt does not name. The parser also stays tolerant (a bare list, other list names, a `scene` wrapper; an object with no known shape is left out and the rest drawn) for models that ignore the prompt.

## Consequences
Changing the scene format or adding a shape is one edit to the contract plus the canvas code; a missed side fails a test instead of reaching a user. The scene line is longer by the shape list; the 8k-window request-size test (`TestFirstChatRequest_FitsAnEightKWindow`) was tight; ADR-0126 made the memory block give way, so the profile's prose needs no trimming for it. Only the built-in files are rendered, at catalog load; a user profile made by duplicating one carries the rendered text (handlers copy `Profile.Instructions`), and one written by hand is used as written.

## Alternatives considered
- **A contract test alone** — catches drift but still hand-writes the line twice.
- **Generate TypeScript from the Go side** — a codegen step in the build; heavy for one list.
- **Import the JSON into the frontend constants** — the frontend would then depend on a path in the backend tree; a test comparing the two keeps both builds independent.

## Links
- ADR-0124 (canvases); SPEC discovery-panel.md 2.113(d); `docs/learnings/admin-ui.md` 2026-12-09.
