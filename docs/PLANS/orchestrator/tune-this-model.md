---
status: partial
updated: 2026-12-24
subsystems: [orchestrator, automation, admin-ui]
---

# Tune this model

**Status:** partial. Phases 1 to 4 and a full tune started by hand are built (2026-12-24); nothing was measured on a real model yet. The owner asked for it on 2026-12-24 and chose the two modes below.
**Related:** SPEC-005, SPEC-007, [orchestrator hub](../../subsystems/orchestrator.md), skill `llamacpp-setup`.

## Problem
Each local model wants its own llama-server arguments, for quality and for speed on the owner's machine, and finding them by hand takes long. Nothing here suggests, measures or compares them.

## What the owner asked for
1. **Quick tune**: "when I have a new model and don't know its args". Started by a button, now, and short.
2. **Full tune**: configured and scheduled, for a goal: quality, balanced or performance.
3. No overhead when a model starts for the assistant, and no test during normal use.
4. Charts on the model page of how the model behaves with different settings and presets.

## Rules
- **Never on a model's start.** A start only reads the saved arguments, as today.
- **The owner's use goes first.** A tune takes the model slot through the gate (`backend/internal/core/runlane/modelgate.go`) as the lowest user: it does not start while anything holds or waits for a model, and gives way when anything asks for one (built as `Scheduler.ClaimIdle`, not `PreemptModelHolder`: ADR-0179). Finished measurements are kept and the tune goes on later. Giving way still costs the owner one load of their own model.
- **Suggest, never apply.** The result is a preset beside the current arguments, with the difference shown; the owner presses Apply, and can go back.
- **One change at a time against a recorded baseline** (learnings `orchestrator.md`: a K-cache moved from f16 to q8_0 likely aggravated a repetition loop).
- **A setting that can change answers passes the quality set first**: cache types and every sampling value.
- **Memory is checked before each load.** On shared memory an overfill hits the whole computer.

## The two modes

| | Quick tune | Full tune |
|---|---|---|
| Started by | *Tune now* on the model page | a schedule or quiet hours, set per model |
| Goal | arguments that work and run well | quality, balanced or performance |
| Steps | the model's own values, memory fit, a small speed search | the quick steps, a wider speed search, then the quality set with sampling values and thinking budgets |
| Bound | a time limit shown before it starts | a time limit per night; goes on the next night |
| May suggest | context, GPU layers, batch sizes, the model's own sampling values | those, and cache types, speculative decoding, sampling, thinking budget |
| Result | one preset, marked "speed only, quality not tested" | up to three presets, one per goal, with their measurements |

How the goals choose: *performance* takes the fastest preset whose quality is not below the baseline by more than the noise of repeated runs; *quality* takes the best score and breaks ties by speed; *balanced* takes the best score among presets that keep a set share of the fastest speed.

## Facts to build on
- **The launch temperature is not always what runs.** The assistant sends the temperature saved for the model in the app when it is above zero (`backend/internal/core/assistant/stream.go:124`), and that beats the launch flag. With none saved it sends none (`omitempty`, `backend/models/llm_messages.go:120`) and the server's own applies. So the tune sends sampling values with each request, as the assistant does, and saves them where the assistant reads them. No restart is needed between them.
- The model file is read already, for seven basic fields and no sampling values (`backend/internal/core/llm/metadata/gguf_scanner.go`). The flags of the installed llama-server are known (`backend/internal/core/llm/providers/llama_options.go`).
- Writing speed is recorded per call (`backend/internal/core/proxy/usagecount/client.go`). `Timings` (`backend/models/llm_messages.go`) lacks prompt speed and the accepted share of drafted tokens.
- Evals to start the quality set from: `scripts/prompt-eval.py`, `scripts/window-eval.py`.
- Reported by a research pass on 2026-12-24; the fit and the sampling values were checked when built, and the fit works a little differently (learnings `orchestrator.md`): llama.cpp fits unset context and GPU layers to free memory by itself, and a set `-ngl` or `-c` turns that off; it applies `general.sampling.*` from the model file unless a flag overrides them; `llama-fit-params` prints the fit and `llama-bench` measures listed combinations but chooses none; outside tuners measure speed only.

## Phases

| # | What | Acceptance check |
|---|---|---|
| 1 | Show the model's own values beside the saved arguments and app settings, with what wins where | for a model with stored sampling values the page names each value in force and where it comes from |
| 2 | Quick tune: memory fit and speed search at the lowest priority; results kept per model file, computer and llama.cpp build | a chat sent during a tune gets the model without pressing anything, and the tune goes on afterwards; a model's start does no extra work |
| 3 | Charts on the model page | current settings marked on each; results of another model file or build are marked out of date |
| 4 | Quality set with repeated runs, and its noise | the same settings measured twice give no "better" preset |
| 5 | Full tune: goal, schedule or quiet hours, going on over nights | a tune cut off on one night ends on a later one with no measurement repeated |

## Charts
- Reading and writing speed of each preset, with the memory it took.
- Quality against speed, a dot per preset.
- Speed as the chat gets longer.

## Decided with the owner (2026-12-24)
- Quick takes at most 10 minutes. Full takes a time the owner picks at each start, 30 minutes unless changed.

## Chosen while building, for the owner to confirm
- *Balanced* keeps 80 % of the fastest speed.
- The ten tasks are in `backend/internal/core/modeltune/questions.go`.
- Servers on other computers are not tuned: their memory and exits cannot be seen from here.

## Remaining Work
Built: phases 1, 2, 3 (all three charts) and 4, and a full tune started by hand, which goes on where an earlier one ended.

1. The owner runs the first real tunes ([handoff](tune-this-model-handoff-2026-12-24.md)). The check of phase 4 (the same settings twice give no "better" preset) holds in a simulation only.
2. Not built: starting a full tune by a schedule or quiet hours (phase 5). A 4-hour full tune started in the evening does nearly the same; build it only if the owner still wants it.
3. Not tried by a tune: speculative decoding, thinking budgets, and sampling values other than temperature.

A tune reports the longest context that fits and suggests a shorter one only when the saved one does not fit; it does not suggest a longer one, because that is slower and not measured as better.
