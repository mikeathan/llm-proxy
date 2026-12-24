---
status: partial
updated: 2026-12-24
subsystems: [orchestrator, automation, admin-ui]
---

# Tune this model: handoff

**Plan:** [tune-this-model.md](tune-this-model.md). **Contract:** SPEC-005 1.17, SPEC-007 §V.2, ADR-0179 (proposed).

## State
In a pull request from the branch `claude/tune-this-model`. It starts from `claude/around-me-map-views` (the map work, its own pull request), because both change `frontend_dist/index.html` and a few lists in the docs: merge the
map first, then move this branch onto `main`.

Built: *Values in force* and *Tune this model* (quick and full) in the editor of a local model: `backend/internal/core/modeltune/`, `backend/internal/core/llm/trial.go`, `backend/internal/core/runlane/idle.go`,
`backend/internal/app/modeltune.go`, `frontend/src/components/models/ModelTune*.vue`, `ModelQualityChart.vue`, `ModelSpeedChart.vue`, `ModelValuesInForce.vue`.

**Not run:** any real model. Everything was checked with fakes, and the giving way with the real lane and runtime and a made-up llama-server (`modeltune/gives_way_test.go`).

## Left, in order
1. **Owner: a quick tune**, after a deploy, on a small model that is not the daily one: Models → edit a model → *Tune this model*. Note the minutes used, and *Memory* of a row against the memory page while that model runs with the
   same arguments (the estimate that guards a load was compared with llama.cpp for the context cache only).
2. **Owner: a full tune** of 30 minutes on the same model. Note whether it finished in that time, and which tasks were missed: a task that every set misses says nothing and should be replaced (`checks` in `model-tunes.json`).
3. **Owner: during a tune, send a chat** to the daily model. It must answer without anything pressed. The tune says *Waiting* and goes on about 5 minutes after the last use.
4. **Owner: confirm** the 80 % of *balanced*, the ten tasks, and ADR-0179 (then set it to accepted).
5. Phase 5 (a schedule) only if a long full tune started by hand is not enough.

## Traps
- A measurement counts only for the same file, computer, build and environment (`models.TuneSubject`). A new llama.cpp build makes all of them out of date. Answers also count only for the same `questionSet`.
- `modeltune.search` and `plan` keep no state: change their order or margins and old measurements still fit in.
- The memory figure of a row is the free memory before less the free memory after, so another program that grows meanwhile is counted in.

**Start with:** `backend/internal/core/modeltune/search.go`, `compare.go` and their tests.
