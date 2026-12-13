---
status: active
date: 2026-12-09
last_reviewed: 2026-12-09
related_specs: [SPEC-003, SPEC-012]
related_plans: []
---

# 3D scene topics, taught only when a request needs them

**Status:** active — built in PR #402 (phases 1-5; decision in ADR-0129); left: a real-phone check, no 2D mode. Builds on ADR-0128 / PR #402 (the scene look and its words); stack on that branch or wait for its merge.

## Goal
More of what a scene can say (text labels, groups, animation paths, charts, extruded and lathed shapes), with **no cost to an everyday chat**. A request that
needs a topic teaches it for that request only; every other request is byte-identical to today's.

## Decision (owner, 2026-12-09)
Extras are on demand: "they might not be requested at all and could be a one-off." The always-on scene line stays at the core (about 473 characters).

## Why not a tool (verified)
Tool schemas sit in the fixed part of every request (ADR-0126: "a new tool on a small window squeezes memory"), and `toolpolicy/small_window.go` already trims
tools on a small window. An always-listed `scene_reference` tool would charge every chat. A tool offered only on trigger turns is a possible later variant
(it adds a round trip), not the first choice.

## Design: inject by a fixed rule, no tool, no model call
1. **Slot.** `prepareMessagesForTurn` (`backend/internal/core/assistant/stream.go`) already appends per-run recall to the run's user message "after the stable prefix"
   (`recall_memory.go`), so the head system message stays byte-identical and the local KV cache is kept. Topic text rides the same way: request copy only, never stored in history.
2. **Gate on scene context, not on topic words.** Bare words such as label, text, group or path are generic ("group these files", "text me", "the file path") and
   `model`, `render`, `draw` and `diagram` are worse (model usually means an LLM, a diagram usually means Mermaid). The gate is true only when (a) the conversation
   already holds a ` ```scene ` fence (an edit of an open scene), or (b) the user's message says `3d` or `scene` explicitly, or (c) a later explicit UI control
   (a "3D scene" chip next to the composer) is on. Nothing else teaches the topics.
   **Option to decide, with a measured cost:** on a gated turn inject *all* topics (one rule, a missed topic cannot happen, the cost lands only on rare 3D turns) rather than
   matching topic phrases. The plan already requires the all-topics request to fit the 8k limit, so measure the all-topics block first and choose by its size.
3. **Words live in the contract.** Each topic's trigger words, fields and a tiny example go in `scene_contract.json` (ADR-0125); `scenePrompt.test.ts` holds the
   validator to the same fields, so prompt and renderer cannot drift. The validator accepts every field whether or not a trigger fired.
4. **Budget.** At most about 300 characters a topic. A turn that triggers every topic must still fit the fixed-parts limit on an 8k window (extend `request_size_test.go`).

## Phases (each with its acceptance check)
| # | Slice | Acceptance |
|---|-------|------------|
| 1 | Topic injection mechanism + `groups` + `text` (labels drawn as a texture, never HTML) | A request with no trigger is byte-identical to today's; a triggered one holds exactly the matching topics; 8k fits |
| 2 | `animation` (keyframe paths, clamped) | Validator and `pose(t)` tests; the framing counts the whole path |
| 3 | `charts` (bar, line, pie from plain numbers) and procedural builders (`extrude`, `lathe`, `tube`) with hard point limits | Limits tested; a dropped point is told, not silent |
| 4 | Persistence and export (workspace `.scene.json`, GLB/OBJ/STL/PNG) | Round trip: save, reload, same picture |
| 5 | Optional renderer extras on the expanded and still views only: bloom, ambient occlusion (new dependency: ask first) | No change to an inline view's frame cost |

## Constraints
A scene stays data, never code. No texture or model URLs (egress). Every list has a hard limit. Heavy effects never run inline on a phone.

## Open questions (for the owner)
- Stack the new branch on `claude/scene-look-tiers` (PR #402) or wait for it to merge?
- Inject all topics on a gated turn, or match topic phrases inside the gate (decided by the measured size of the all-topics block)?
- Add the explicit UI control (c)?

## Remaining Work
All five phases are built (note + chip, groups/text, paths, charts/builders, save/export, bloom on still/expanded, occlusion on still). Left: a real-phone check of the expanded view with bloom; a 2D scene mode was not built as a second renderer: a Top view button (ADR-0142) looks straight down on the same camera (built 2026-12-12). Carried from the 3D scene controls handoff (merged in #399, v0.191.0; harvested 2026-12-09): a real two-finger pinch on a phone, inline and expanded (inline `touch-action: pan-y` on iOS Safari is the doubtful case; if the browser takes the pinch, drop inline pinch or try `pan-y pinch-zoom`), and the owner's call on the inline cap (`30rem` in `.canvas-stage--scene`, one number). Trap: happy-dom's `WheelEvent` drops `ctrlKey`; first command `cd frontend && npx playwright test e2e/assistant-canvas-touch.visual.spec.ts --project=mobile`. Once merged, harvest into ADR-0129 and archive.

## Prior art (searched 2026-12-09; figures are reported by secondary sources and unverified)
- **Anthropic Agent Skills:** a name and description always loaded, the full body only when a request matches, bundled files only as needed. Our always-on core line is that first tier.
  [Anthropic engineering](https://www.anthropic.com/engineering/equipping-agents-for-the-real-world-with-agent-skills) · [platform docs](https://platform.claude.com/docs/en/agents-and-tools/agent-skills/overview)
- **Anthropic tool search (`defer_loading`):** most tool definitions stay out of context until found by search; keep the 3 to 5 most used loaded. Reported savings of 85% and a search tool of about 500 tokens are from secondary sources.
  It costs an extra search step. [docs](https://platform.claude.com/docs/en/agents-and-tools/tool-use/tool-search-tool) · [engineering](https://anthropic.com/engineering/advanced-tool-use)
- **ChatGPT canvas:** a model trained to decide when to open it (kept from over-triggering, biased against it for coding), plus explicit user triggers ("use canvas", a slash command, the composer toolbox);
  over-triggering is a known complaint. Launch post is from October 2024 and the help page says newer models do not support it, so behaviour may have changed. [launch post](https://openai.com/index/introducing-canvas/) · [help](https://help.openai.com/en/articles/9930697-what-is-the-canvas-feature-in-chatgpt-and-how-do-i-use-it)
- **Gemini Canvas:** the consumer app has the user pick Canvas from the tools menu; Deep Research opens one by itself; Gemini Enterprise also accepts a prompt that implies a document. Not confirmed whether a plain prompt ever opens it. [help](https://support.google.com/gemini/answer/16047321?hl=en)
- **Scene generation research:** JSON scene graphs for layout (Roblox Cube, ReSpace) and code generation (SceneCraft, Blender). Our data-only scene is the first kind. [Cube](https://arxiv.org/pdf/2503.15475) · [SceneCraft](https://arxiv.org/pdf/2403.01248)
- **Takeaway:** nobody matches keywords in the user's text: the model routes it, or the user says so. We diverge on purpose: the vendors run large models on big windows and can pay a round trip and trust model routing; a small local model routes unreliably, so a deterministic gate on explicit scene context is justified here.
