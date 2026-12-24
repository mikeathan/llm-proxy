---
id: ADR-0179
title: A tune of a local model is an idle hold, not a job in the lane
status: proposed
date: 2026-12-24
subsystems: [orchestrator, automation, admin-ui]
supersedes:
superseded_by:
---

# ADR-0179: A tune of a local model is an idle hold, not a job in the lane

## Context
The owner wants a model's arguments measured on their machine, with their own use always first and no work on a model's start (plan `orchestrator/tune-this-model.md`). A measurement needs the local model for minutes, and
llama-server has to be started again for each set of arguments. The plan named `PreemptModelHolder` as the way to give way.

## Decision
- **The tune takes no place in the lane.** `Scheduler.ClaimIdle` gives a hold only when nothing runs, is queued or waits for the local model. The first admission of any kind cancels it and goes on at once, so nobody waits for a tune.
- **A measured server is a trial, never the active model** (`llm.Trial`): its own arguments, a free port on 127.0.0.1, no request routed to it. `GetInstance` for a local model stops it, and the start that follows waits for its exit.
- **The next step is worked out from the measurements** (`modeltune.search`), so there is no progress to save: a tune that was cut off, by a chat or a restart, goes on without repeating one.
- **After giving way, or a restart of the service, it waits until the models were unused for 5 minutes**, the time background calls already keep (ADR-0071).
- **Two kinds, chosen by the owner on each start.** Quick measures speed and takes at most 10 minutes. Full also checks the answers and takes as long as the owner picks, 5 to 240 minutes, 30 unless changed. Both end sooner when nothing is left to try.
- **A setting that can change answers is suggested only after its answers were checked**, on ten tasks with a fixed right answer, three times each. A difference within the luck of repeated runs does not count.
- **Speculative decoding is tested, on ordinary requests.** It was left out at first, because the sample text repeats itself and is easy to guess; the questions now end on a request of their own.
- **How much of the graphics card stays free is the owner's choice** on each start, 1 GB unless changed. It outranks speed: arguments that leave less are never suggested, and slower ones that keep it are.

## Alternatives
- *A job in the lane, preempted by others* (the plan's wording): preemption is a setting the owner can switch off (`preempt_automations`), it comes with a grace of up to 10 s, and another automation would queue behind the tune instead of going first.
- *`llama-bench`*: it measures listed combinations, but it is another program with other flags than the server the arguments are for.

- *A model that judges the answers*: it would need a second model in memory, or judge itself, and its verdict varies too.
- *Searching the number of GPU layers for the wished free memory*: llama-server works it out itself (`--fit-target`) when the layers are not set, in one load instead of several.
- *Taking the arguments from the model's page on Hugging Face*: the pages looked at (three, 2026-12-24) give sampling values, which the model file often holds already, and at most the flag for drafting. The speed arguments depend on the card, the memory and the processor of this computer.

## Consequences
- The check errs on the safe side: a small real gain is not suggested, and an equally good faster set is sometimes passed over (numbers in the learnings of the orchestrator).
- Giving way costs the owner one load of their model, as the plan says; the load that was cut off is measured again.
- A stack's question that runs outside the lane is seen by asking the loaded server whether it is answering (`/slots`), and it stops a trial through `GetInstance`.
- While a tune runs, the memory is in use although no model is shown as running.
