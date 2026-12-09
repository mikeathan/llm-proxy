---
id: ADR-0129
title: 3D scene extras are taught for one request by a note gated on the 3D scene chip or scene context, never by a tool
status: accepted
date: 2026-12-09
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0129: 3D scene extras are taught for one request by a note gated on the 3D scene chip or scene context, never by a tool

## Context
A scene can say much more than the always-on prompt line teaches (groups, text labels, animation paths, extruded/lathed/tube builders, charts). Owner decision: extras are on demand, so an
everyday chat costs nothing (the always-on line stays at the core, 473 characters).

## Decision
1. **A note, not a tool.** A tool schema sits in the fixed part of every request (ADR-0126). The extras ride a context note (`prompts.SceneTopicsNote`, 644 characters) appended to the model's
   copy of the last user message only, like the helpers note: never persisted, never in the head system message (the KV cache is kept), ignored by recall (`ContextNotePrefix`).
2. **Gate on scene context, never on generic words.** The note is added when the "3D scene" chip is on (`use_scene`), or the user's own words match `3d`, `scene` or `.scene.json`, or the last
   assistant message holds a `scene` fence (an edit). Label, text, group, path, model, render, draw and diagram are not triggers.
3. **All topics on a gated turn** (one rule, a missed topic cannot happen); the cost lands only on 3D turns. The 8k-window request-size test passes with the note.
4. **Words in the contract** (`scene_contract.json` `topics`, ADR-0125); the validator accepts every field whether or not the note was sent. Every list is bounded (depth 3, 50 labels, 64 points,
   50 chart values); a chart expands at parse time into solids; a label is a canvas sprite, never HTML or a font fetch.
5. **The look gains two effects, on a still or expanded view only.** Bloom (a glow solid on a scene that names a `background`; bloom destroys transparency) in the expanded view and the still,
   ambient occlusion in the still only (`sceneEffects.ts`, three.js's own composer, no new dependency). An inline live view never runs them: software GL stalled on per-frame occlusion in the
   expanded phone test, so occlusion is for a picture drawn once.
6. **The scene lives in the workspace and exports.** `canvases/<key>` via the workspace write, plus PNG, GLB, OBJ, STL and source (`canvasExport.ts`, exporters loaded on use).

## Amendment 2026-12-09: animated 2D artwork uses the same pattern
`AnimationNote` (about 400 characters) is added to the model's copy of a message that asks for animated artwork: an animation word (animate, animated, animation, gif) beside an art word (svg, drawing, image, logo, icon...), or "animate it" after an `svg` answer, or an edit of an svg that holds `<animate` or `@keyframes`. A 3D scene context (words, a scene answer or the switch) takes over, so the two notes never share a message. An svg answer is found by its `<svg` markup, not its fence word. It is conditional ("if you draw it") so a coding question that trips the gate is not told to draw. An `<img>` plays SMIL and CSS keyframes (checked in a real browser), so the note names both. Chat canvases that move stay inline; PNG export is a still.

## Alternatives considered
- **A `scene_reference` tool:** charges every request or adds a round trip.
- **Phrase matching inside the gate:** not needed; all topics fit.
- **Keyword triggers on the user's text:** generic words over-trigger; the vendors route by model or an explicit user control, and we offer the control (the chip). For animation there is no switch: the same words-and-context gate is the only trigger.

## Links
Amends ADR-0125 and ADR-0128; builds on ADR-0126, ADR-0127. Plan `docs/PLANS/assistant-ui/scene-topics-on-demand.md`; SPEC-003 changelog 2.116; learnings `docs/learnings/admin-ui.md`.
