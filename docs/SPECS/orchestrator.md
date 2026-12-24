---
id: SPEC-005
title: Orchestrator / Budget
version: "1.20"
status: stable
last_updated: 2026-12-24
constitution_references: [VI]
related_specs: [SPEC-001]
supersedes:
---

# SPEC: Orchestrator / Budget

## Changelog

- **1.20 (2026-12-24)** — **The search for models can be narrowed.** `GET /admin/api/modelhub/search` takes `kind` (`chat`, `vision`, `transcribe`, `speak`, `image`, `video`, `embed`) and `size` (`gpu`, `memory`, `small` under 4B, `medium` to 15B, `large` to 40B, `huge`); an unknown word sets no condition, and a pasted link ignores both. It answers `{models, more}`; `more` comes from the hub's next-page link.
  A model carries `kind`, `tools`, `thinking`, `about_bytes` (its usual 4-bit file, estimated) and `fit`; a file carries `need_bytes`. The overview has `limits`, the most parameters this computer holds. `parameters` is left out where the hub measured a helper file. The storage report names `attention.json` and `followups.json`.
- **1.19 (2026-12-24)** — **A quick tune covers more in its 10 minutes** (ADR-0179). A measurement asks two questions, of 512 and 4096 tokens instead of 512, 2048 and 8192, and 256 tokens are written to each, so a load and its questions take
  about 70 s. Each question ends on an ordinary request in the model's own chat template (`/apply-template`), with the temperature the app sends or the server's, so drafting is measured on an ordinary answer. One setting at a time,
  the widest first: the split between card and processor (also when the arguments put all layers on a card that is then full, under 256 MB free), drafting left out, or `draft-mtp` where the model file has layers for it
  (`<arch>.nextn_predict_layers`), threads (the real cores, or three quarters of them; not when the whole model is on a card with room), a larger micro batch, the number of drafted tokens (1 to 6), a smaller micro batch. A tune that runs out of
  time goes on at the next *Tune now*. A kind of drafting other than `draft-*` is left alone. A measurement holds the version of its questions (`questions`); those of an older version do not count and are dropped at the next start.
- **1.18 (2026-12-24)** — **The owner chooses how much of the graphics card a tune leaves free** (ADR-0179). `POST /admin/api/models/tune` also takes `keep_free_mb` (1024 when absent, 0 is no limit) and `again` (drop what was
  measured of this model and measure all of it once more). Arguments that leave less than that, by more than 256 MB, are measured and shown but never suggested and never the best for a goal. When the saved arguments leave less,
  the tune tries them with the GPU layers left to llama-server and `--fit-target` at the wish, and takes that **even when it is slower**; `faster` is then below 0. The same is tried when saved arguments that set the layers do not start at all.
  When nothing leaves enough, the tune ends without a preset and
  says so. Without a card that can be read the wish does nothing. A measurement also holds `card_free_mb` and `busy_percent` (the processor's load just before it; the page warns from 20 %), a running tune names the arguments it
  measures in `trying`, and the view gives `default_keep_free_mb`. When there is a card, measurements without `card_free_mb` are dropped at the next start: their memory could be that of the model before. A tune still applies
  nothing by itself: *Use these settings* fills the editor, and *Save model* beside it saves.
- **1.17 (2026-12-24)** — **Values in force, and a quick or full tune** (`core/modeltune`, ADR-0179). (1) `GET /admin/api/models/values?name=` names each setting of a saved local model, the value that holds and who decides it:
  what the app sends (the saved temperature), then a llama-server argument, then `general.sampling.*` of the model file, then the server's default. The file and the program are read when the page asks, never when a model
  starts. Variables of the server's environment (`LLAMA_ARG_*`) are not looked at. (2) `GET`/`POST`/`DELETE /admin/api/models/tune` read, start and stop a tune: `{"name", "kind", "limit_minutes"}`. `quick` measures speed and takes at most 10 minutes; `full` goes on to the answers and takes 5 to 240 minutes, 30 when none is given. It loads
  the model with one setting changed at a time (a shorter context when the saved one does not fit, GPU layers left to llama-server, a larger or smaller micro batch) against the saved arguments measured twice; a gain counts
  above 5 % and above the difference of those two runs. Free memory is checked before each load and an unreadable one stops the tune. It runs only on an idle hold of the local lane (SPEC-007 §V.2). It saves no argument: the
  preset of a quick tune is marked as speed only, and the owner puts it in the editor and saves. A measurement holds for one model file, computer, llama.cpp build and environment, and is kept in `model-tunes.json` (500 at most).
  (3) **The answers** (full only). On top of the fastest arguments it tries what can change answers: a q8_0 context cache when the owner set no cache type, and the temperatures 0.2, 0.6 and 1.0 when the app sends none. Each set, and the
  arguments of now, does ten tasks with a fixed right answer three times (`modeltune/questions.go`: which tool to call or none, using a result, ignoring an order inside it, drafting a panel, finding a fact in a long text). `options`
  names the best set for each goal: *quality* the most right answers, *performance* the fastest that is not worse, *balanced* the most right answers among those with at least 80 % of the fastest speed. A difference counts only beyond the
  luck of repeated runs. Raise `questionSet` when a task changes: older answers then no longer count.
- **1.16 (2026-12-23)** — **A model download leaves room for other devices.** Unless `local.download_full_speed` is true, a download keeps to `modelhub.GentleBytesPerSecond` (5 MB/s); the limit is asked for as the
  bytes arrive, so a change holds for the one under way. `GET`/`PUT /admin/api/modelhub/downloads/speed` (`{"gentle": bool}`) reads and sets it. An unlimited one took the server's whole Wi-Fi link, and the page that
  could have paused it was out of reach of a phone.
- **1.15 (2026-12-22)** — **What a local model is started with.** (1) A model without arguments of its own runs with `local.default_args` and follows a later change of them (`WithDefaultArgs`,
  `ModelConfig.ArgsFromDefaults`); they are never copied into its saved entry. On `PUT /admin/api/models` an absent `args` keeps the model's own and `[]` goes back to the defaults. (2) `-m`, `--model`, `--host`
  and `--port` are the app's: saving them, for a model or as defaults, is a 400 (`CheckLaunchArgs`), and a saved one is left out of the launch with a warning (`SanitizeArgs`). llama-server obeys the last
  value of a repeated flag, so a model's own `--host 0.0.0.0` used to open its server to the network. (3) `GET /admin/api/engine` says which llama-server is configured and which options it takes, read from
  its own `--version` and `--help` (`LlamaInspector`: 10 s, 1 MiB, remembered until the file changes).
- **1.14 (2026-12-22)** — Model files can be downloaded from Hugging Face into `local.model_dir` (`core/modelhub`, ADR-0164): one at a time, checked against the publisher's SHA-256, continued after a
  restart unless paused. The folder scan lists a model split over several files once, with the size of all of them, and offers a second quantization of a model that is already added.
- **1.13 (2026-12-12)** — **The stream's token count follows the real size of text, for local and cloud alike.** `StreamInterceptor` (`stream_interceptor.go`) counted content at 0.5 token per byte (the server's tokenizer gives 3.7-4.9 bytes per token), so every stream was cut at about half its `max_tokens`. Content is now 0.22 token per byte (0.25 inside a ``` fence), with the fraction carried between deltas (a one-token delta is a few bytes and used to round to zero), so the client cut sits just above the server's own length stop and stays a backstop. Reasoning is still 0.5 per byte: `interceptorReasoningFactor` in `assistant/stream.go` corrects for it. Each stream counts on its own copy (`StreamInterceptor.ForStream`); the shared one let two concurrent streams flip each other's code-fence state. The client cut is `max_tokens` x `contentCutMargin` (1.2, as the reasoning cut already carries `interceptorReasoningFactor`) so it never wins a race with the server's own length stop (without the margin a 1% estimate error decided whether a long answer got its continuation), and the content character cap (`streamCharCapMultiplier`) is 7x `max_tokens` (was 4x), above that cut (about 5.5x). **A length-truncated answer is continued only if the continuation request fits the window** (`maybeContinueTruncated` measures, with `measureRequest`, only what the sieve never removes: system prompt and tools, the question, the answer's partials and the nudge; old tool results are the sieve's to trim as on any turn). The rule holds a **local** model only: a cloud `ContextBudget` is a cost allowance, not a window. On a 16k window it allows one continuation, then the stitched answer is delivered; elsewhere `lengthContinuationMax` (2) bounds it as before. Measured on Qwen3.6 at 16k, 3 samples per cell (`docs/audits/2026-12-12-stream-counter-and-short-schemas-ab.md`): the 2,500-word stress answer completes 3/3 (was cut 3/3), no `token budget exceeded` line, reasoning 12/12, General profile 21/21. Limits: ratios measured with LFM2.5's tokenizer only; Cyrillic (4.9) and Japanese (5.8 bytes per token) are still cut before the server; an answer past the old cut (about 9k characters on a local 16k window, about half the cap on cloud) now takes a second call instead of ending mid-sentence; answers under the old cut are one call either way; a runaway stream now runs to about 5.5x `max_tokens` bytes (was 2x) before the cut if the server ignores `max_tokens`. The three largest manifest tool schemas (`newsroom_follow`, `schedule_reminder`, `memory_update`) are about 600 characters shorter (about 150 tokens; the cron field order, the `when` example and the `expires` hint are kept) (ceilings pinned by `TestLargeToolSchemas_StayShort`): the first sieve of the 8-turn chat comes at turn 6 instead of 5, with 3 firings instead of 5.
- **1.12 (2026-12-12)** — **A local window of 16,384 tokens or less reserves at most 4,096 tokens for the answer.** `LocalBudgetPolicy.Derive` (no explicit `max_tokens`) takes `min(ctx/3, smallWindowOutputReserve)` when the serving context is `<= smallLocalWindow` (16384); larger windows keep `ctx/3`, and so does 8192 (2730 is already below). On a 16k window `max_tokens` moves 5461 → 4096 and `context_budget` 43692 → 49152 characters (about 1,365 more prompt tokens). Because `max_tokens` is shared, the derived think budget (`max_tokens / 3`) falls 1820 → 1365, and stuck detection (`× 2`) and the stream content cap (`× 4`) shrink with it. The stream interceptor ends a stream at `max_tokens` counted at ~2.2 characters per token, so the answer cap is ~9k characters (the server counts ~4.7 characters per token on prose, so the interceptor over-counts about 2x: see the audit; headroom for a ~1,200-word answer is 7-15%). **Measured, not assumed** (Qwen3.6, 16k, 3 samples; `docs/audits/2026-12-12-small-window-reserve-ab.md`): 3072 cut every ~1,200-word answer and was rejected; 4096 completes them, keeps reasoning and the General profile intact, and delays the first sieve by a turn. `toolpolicy.smallWindowBudget` derives from the same policy, so a 16384 window still keeps every tool. Explicit `max_tokens` is unchanged. Plan: `PLANS/ARCHIVE/cross-cutting/small-local-window-room-handoff-2026-12-11.md`.
- **1.11 (2026-12-11)** — **A local model that cannot start is not launched at every request.** The first retry after a failed launch is immediate; from the second failure in a row the manager refuses further launches with `models.ErrModelFailing` for 10 s, 30 s, 2 min, then 15 min, saying why and when (`startBackoff`, `startSpacingLocked`). The reason is the server's own last error line, not "exit status 1", and is in the status line (`model_error`) and the run's error. The owner's own Start (the Models page and its API, `WithExplicitStart`), a changed launch (path, arguments, environment) and a serving model end the spacing; nothing retries by itself, a launch is tried again only when something asks for the model after the wait; a launch under way clears the stale reason. The Models page shows `model_error` while no model runs.
- **1.10 (2026-12-09)** — An outside caller's `/v1/chat/completions` body is read once, at most 32 MiB (`maxInferenceBody`); a larger one is refused with 413 before any model starts or any provider is called. A provider's error answer is read up to 64 KiB (`providers.ReadErrorBody`).
- **1.9 (2026-12-05, v0.171.1)** — An add form's pre-filled tier defaults are not an override. On a model ADD, a `max_tokens`, `context_budget` or `max_steps` equal to the provider's tier default (`provider_defaults`, `assistant.ProviderTiers`) is the form's own value and is not persisted under `model_overrides` (`explicitTuningOnAdd`); a value the owner typed still is. A `max_steps` equal to the tier default stays on the model but is not saved as an override. Before, an untouched add of a cloud model with a published 1M window saved `context_budget: 30000`, and the override was applied over the derived budget on every later sync. Edit, local workloads and the budget policies are unchanged.
- **1.8 (2026-12-01)** — A loading model is protected only while someone still wants it (v0.151.0). The two-minute
  `loadingGrace` of 1.7 (3) now also needs a caller to have asked for the loading model within the last 15 seconds
  (`loadingAskWindow`; `RunningModel.AskedAt`, set at the start and on every `GetInstance` for it). A waiting chat asks every
  `ModelStartPollInterval` (3 s) and a `/v1` client after its `Retry-After: 1`; a chat stopped while its model loaded asks no
  more, so a request for another model may stop that load instead of waiting out the grace (vertex 2026-12-01: a new chat
  waited 90 s behind a stopped chat's model). `proxy.WaitForClient` returns the caller's own cancel as `context.Canceled`,
  not as a model that did not become ready, so a Stop during the wait is a cancel, not "did not finish loading within 5m".
- **1.7 (2026-11-26)** — Local model switching and a provider's session header (v0.145.0; review
  `audits/2026-11-26-assistant-automations-service-review.md` B1–B4). (1) A start of a local model waits until the last
  server told to stop has exited, so it never finds its port still held (`awaitStopLocked`). (2) `UpdateModel` restarts
  the running model only when its launch changes (arguments, model file, environment); a settings save that changes none
  of them leaves it running (pitfall 81). (3) A request for another local model does not stop one that is still loading (its
  server has not reported its window yet; llama-server opens its port before the model is loaded): for up to two minutes
  after its start the caller is answered "starting" and waits (`loadingGrace`). The owner's own Start on the Models page
  is exempt (`WithExplicitStart`). The running side of the launch comparison is what the server was started with
  (`RunningModel.LaunchArgs`), so a model-host change made just before the save restarts it. (4) A provider
  manifest may name a `session_header`; every chat request to that provider then carries a stable id per conversation,
  derived from the request (model plus first system and first user message, `providers.ConversationSessionID`), for
  the service's own calls and for outside `/v1` callers that send none. **OpenCode Go** (`opencode-go`,
  `https://opencode.ai/inference/go/openai/v1`, `x-opencode-session`) is the first provider that names one.
- **1.6 (2026-10-21)** — The think-token budget is only as good as the output cap it is derived from (`max_tokens / 3`): on the
  incident run the stale cap (87,381, from the 262k training window) gave a 29,127-token budget on a 16,384-token window, so the
  stream interceptor's cut (3x the budget) never fired and a 16k-character reasoning loop ran. Replaying the looping request with
  the corrected budget (1,820 tokens, sent with the wrap-up message) gave 10 of 10 tool calls against 1 of 10 without it, and the
  server enforces it (reasoning stops near the budget). The overflow recovery (`adoptReportedWindow`) now re-derives the budget
  and its numeric projection from the lowered cap, only lowering and never touching a configured one. No temperature default is
  reported (SPEC-001 1.11).

- **1.5 (2026-10-21)** — A local model is handed out only once its server has answered its window. llama-server opens its
  port while it is still reading the weights and answers 503 until it has, so the once-per-start serving-context probe failed
  on a cold start and the run that triggered the start used the stored metadata (the training window, 262144 tokens, where the
  server serves 16384) for all its turns: a 699,052-character budget, a result cap at its ceiling, and a request that overflowed
  the real window. `ReconcileLocalServingContext` now reports whether the model may be used; while the server is silent
  `GetInstance` returns `ErrModelStarting` (callers already wait on it, chat with a "model is starting" notice), for at most
  `llm.ServingContextGrace` (2 minutes, from the first silent probe since the start), after which the model is used with the
  metadata it has. A context overflow that reports the server's window also lowers the run's output cap and context budget to
  what that window allows (`adoptReportedWindow`; only ever lowers). SPEC-001 §2 unchanged.

- **1.4 (2026-10-18)** — `TokenRatios` (on `Orchestrator.Ratios`) learns, per model, how many characters of a request cost
  one prompt token, from the server's own count (default 3.0, blended 50/50, clamped 1.5 to 6.0, at most 256 models,
  nil-safe, `sync.Mutex`). A local run's character limit is its persisted `ContextBudget` times learned ÷ 4.0
  (`LocalCharsPerToken`, now exported): the budget stays stated at the nominal 4 chars a token and holds the run to the
  token reserve whatever it contains. A cloud `ContextBudget` is a history allowance for cost and is not scaled. Nothing
  persisted or shown changed unit. SPEC-001 1.7.

- **1.3 (2026-10-05)** — Remote llama.cpp behind an OpenAI-style URL is classified **local** from the
  model's own listing entry. `ModelMeta.Serving` / `ModelMetadata.Serving` (`"llamacpp"`) is set per entry
  from `owned_by "llamacpp"`, `meta.n_ctx_train` or a `.gguf` id, persisted with the model, and read by
  `WorkloadClassifier.Classify`; a published context alone never makes a model local. Models saved earlier
  are marked at startup (`RefreshServingFingerprints`, runtime-only). The proxy's own `/v1/models` lists only
  models it serves with llama.cpp as `owned_by "llamacpp"` with `meta.n_ctx_train` (cloud entries carry their
  provider). `ModelInstance.Local` makes the client follow the class (transport and reasoning field).
  Deployment note: an older proxy stamps every model it fronts as llama.cpp, so a cloud model behind it
  would be read as local until that proxy is updated.

- **1.2 (2026-09-29)** — Reference correction (no behavior change): budget-exceeded is signalled by
  `PreFlightResult{Allowed: false, Reason: …}` (surfaced as a `budget exceeded: <reason>` error),
  not a removed `ErrBudgetExceeded` sentinel.

- **1.1 (2026-08-01)** — Cloud Provider Token Budgets amendment. The tier table
  now lives in `models/tuning.go` (leaf package) and the per-provider cloud
  output cap is the tier row (8192), not `ctxLen/3`. `max_tokens ← ctxLen/3` is
  **local-only** (LocalBudgetPolicy). Cloud workloads use the clamp-first
  CloudBudgetPolicy with published capabilities (top_provider/context_length)
  and a tier history budget (20K–50K chars). Vertex and mulerouter providers
  are removed; unknown providers fail closed (no local fallback). Workload
  classification (`WorkloadClass` local|cloud) is the single authority for
  budget, ICU, and reasoning-wire selection.


## I. Intent

The orchestrator manages token budgets across concurrent agent runs and model inference requests.
It prevents individual runs from consuming disproportionate resources, resolves context lengths
from model metadata, and applies provider-tier tuning defaults.

## II. Functional Requirements

### 1. Budget Management

- `Budget` tracks token consumption per time window.
- Each LLM call deducts from the budget (`Spend()`).
- `Refund()` returns tokens on stream failure.
- Runs that exceed their budget are paused or throttled.

### 2. Context Resolution

- `resolveContextLength()` determines the effective context size for a model.
  Resolution is **workload-scoped**, never provider-label-scoped:

  - **Local workloads** (`WorkloadClass == local`): `LocalBudgetPolicy.resolveContext`
    1. `Metadata.Nctx` (serving context from llama.cpp `/slots`) — highest priority.
    2. `--ctx-size` / `--context-size` / `-c` in the model's launch args (`ServingContextFromArgs`): the window the
       server is started with, used until the running server reports its own. `0` (llama-server: use the file's
       context) counts as unset. Added 2026-11-26: without it a model launched with `--ctx-size 8192` was sized by its
       1,048,576-token training context until a run reconciled it. With `--parallel N` > 1 llama-server may split the
       window between slots; the server's report (priority 1) is what corrects that.
       For a model this app launches (provider `local`) whose args set the window, a **stored** `n_ctx` is dropped when the
       config enters the runtime and when it is saved (`orchestrator.DropStoredServingContext`): it was either a
       training-context guess or a report taken under args since changed, and it outranked `--ctx-size` (vertex
       2026-11-26: Ornith at 8192 stored 262144, Nemotron at 16384 stored 1048576). Only the live report, held in memory
       by `ReconcileLocalServingContext`, outranks the args. The add/edit enrichment records `n_ctx` for a local model
       only when a server reported it; a training context stays in `context_length`.
    3. `Metadata.ContextLength` (training context from GGUF), capped by `defaultLocalContextMax`.
    4. `defaultLocalContextLength` (8192) — the universal numeric local fallback.
    The local path NEVER consults `providerCtxDefaults` — a local workload can
    never leak into a 128K/1M cloud calculation.

    The serving context probe (`/slots`) is listing-driven, not host-only: it runs
    for effective-local endpoints **or** any `/v1/models` listing with an entry carrying a
    llama.cpp/local-workload fingerprint (`owned_by "llamacpp"`, `meta.n_ctx_train`,
    or a `.gguf` artifact id). The fingerprint is read **per entry** and persisted as
    `Metadata.Serving`; the probed `n_ctx` is written only to the fingerprinted entries. A **remote**
    llama.cpp host (including one behind an OpenAI-style slug) is therefore a local workload and
    resolves its real serving `n_ctx` — never the training `n_ctx_train` — and the probe result
    overrides any training-derived `ContextLength` (see `docs/PLANS/ARCHIVE/cross-cutting/cloud-provider-token-budgets.md` §3.4).
  - **Cloud workloads**: `PublishedContextSource` chain
    1. published `context_length` / `top_provider.context_length` from the live catalog.
    2. model `Metadata` context (n_ctx serving, then n_ctx_train).
    3. `knownCtx` (model name fragment lookup) — heuristic fallback.
    4. provider tier default context (`models/tuning.go`) — last resort.

- Forgetting to check `Nctx` first causes `max_tokens` and `reasoning_budget` to exceed
  actual server capacity.

### 3. Provider Tuning Defaults

- `models/tuning.go` defines per-provider numeric baselines (MaxSteps, history
  ContextBudget, MaxTokens cap, ToolCallFormat, Prefill, DefaultContext). Reasoning is a
  typed `ReasoningSpec` (mode + effort/flag/budget) in `assistant/reasoning_param.go`:

  | Provider  | MaxSteps | HistoryBudget | MaxTokens | ToolCallFormat | Prefill | Reasoning |
  |-----------|----------|---------------|-----------|----------------|---------|-----------|
  | local     | 25       | 8000          | 2048¹     | (xml)          | false   | ModeThinkTokens (derived) |
  | gemini    | 35       | 50000         | 8192      | native         | false   | ModeEffort (medium) |
  | openai    | 35       | 50000         | 8192      | native         | false   | ModeEffort (medium) |
  | openrouter| 30       | 30000         | 8192      | native         | false   | ModeObject (medium) |
  | nvidia    | 30       | 20000         | 8192      | native         | false   | ModeEnableThinking |

- The cloud `MaxTokens` is the **per-tier output cap**, not an allocation. It is the
  clamp target for the output-cap chain (`min(published, tier)`) — a provider known to
  support larger outputs raises its row independently; a published per-model cap still
  wins (is clamped to) the tier row. This ceiling is deliberate even when a model
  publishes a larger cap: `max_tokens` also sizes stuck detection and the stream
  content cap (`internal/core/assistant/stream.go`, 7x since 1.13), both tuned against the tier value
  (`docs/PLANS/ARCHIVE/cross-cutting/cloud-provider-token-budgets.md` §1.8/§2.5 measured
  stuck detection going dormant at an uncapped max_tokens). Lifting it for a specific
  model requires decoupling those thresholds from `max_tokens` first, not just raising
  the tier row.
- The cloud `ContextBudget` (history budget) is different: the tier row is a **no-data
  fallback**, not a ceiling. `CloudBudgetPolicy.Derive` only clamps the history budget to
  the tier row when nothing model-specific is known (`ContextResolution.PublishedContextKnown`
  false — i.e. the published-context chain fell through to the tier's own `DefaultContext`
  guess). A verified real published context (live catalog, metadata, or a `knownCtx`
  fragment match) is never clamped down to the generic provider-type guess, because
  nothing downstream of `ContextBudget` couples it to the output-cap safety mechanisms
  above — `hotMemoryCharBudget`/`recallBudget`/`ledgerCharBudget` each carry their own
  independent char ceiling regardless of how large `ContextBudget` is.
- Per-model overrides in `settings.yml` under `model_overrides:` take priority. Explicit
  cloud `max_tokens`/`context_budget` edits that differ from the derived baseline are
  persisted (Phase 3); local workloads never persist budget fields (n_ctx-derived). On an ADD, a value
  equal to the provider's tier default is the form's pre-fill, not an edit, and is not persisted (1.9).
- `reasoning_enabled` is a nullable per-model override for provider-native reasoning
  modes. It applies to **all cloud workloads** (openai, gemini, openrouter, nvidia),
  not just NVIDIA/OpenRouter. Whether a provider is toggleable, its default, and its
  wire mechanism are declared in the `ReasoningCapability` table in
  `assistant/reasoning_param.go` and surfaced to the frontend via
  `provider_defaults[provider].reasoning` in `GET /admin/api/state` — the UI renders
  the toggle from that descriptor and never hardcodes provider names. Local workloads
  (`WorkloadLocal`, incl. an OpenAI slug pointed at a loopback URL) are non-toggleable:
  no toggle renders and no wire change occurs.
  - Unset preserves the provider's native default; `ReasoningCapability.DefaultEnabled`
    is `true` for every cloud provider today.
  - ModeEnableThinking (nvidia) → `chat_template_kwargs.enable_thinking`. An explicit
    `false` is serialized as `"enable_thinking": false` (the field has no `omitempty`),
    so a disabled override reaches the wire instead of being dropped.
  - ModeObject (openrouter) → `reasoning.enabled` (explicit `false` still serializes).
  - ModeEffort (openai/gemini) → `reasoning_effort`. **Behaviour change (2026-08-02):**
    a stored `reasoning_enabled:false` now maps to *omitting* `reasoning_effort` (provider
    default) instead of the explicit `medium` sent before; `true` maps to `medium`. Effort
    mode expresses "disabled" as omission (universally safe on Chat Completions) until
    `reasoning_effort:"none"` is verified end-to-end, at which point the resolver flips to
    send `"none"`.
  - **Unset is preserved.** The UI never coerces a model with no persisted
    `reasoning_enabled` into an explicit value on edit, and the persistence layer removes a
    stale override entry when no override remains — so clearing the field restores the
    provider default rather than leaving a frozen value behind.
  - The registration edge classifies workload with the fully-hydrated effective endpoint
    (per-credential `base_url` overrides applied), the same classification used at the
    runtime boundary, so an OpenAI slug whose credential points at a loopback URL is never
    registered as cloud.
  - OpenAI-compatible base URLs (Gemini's compat endpoint, self-hosted proxies) inherit the
    `openai` capability row automatically; a base URL reclassified `WorkloadLocal` is
    excluded by the workload classifier.
- `ApplyMetadataDefaults()` sets `ToolCallFormat` to `"native"` when empty for **cloud**
  workloads only; local/GGUF workloads stay empty (XML text mode).
- ¹ The local `MaxTokens` (2048) is a **display-only prefill** for the UI. At runtime the
  local budget derives from serving context (`LocalBudgetPolicy.Derive` = `ctxLen/3`;
  `context_budget = (ctxLen − maxTokens) × 4 chars/token` — the real tokenizer ratio,
  ≈ 21848 chars for the 8192 default, vs the old `× 2` ≈ 10924 that under-provisioned the
  sieve ~2×). It is intentionally distinct from `assistant.DefaultMaxTokens` (3072), the
  global agent-loop fallback for an unconfigured model.

### 4. Reasoning Budget

- Reasoning wire params are resolved per provider by `ReasoningSpec` +
  `ReasoningParamResolver` (strategy pattern in `assistant/reasoning_param.go`).
  Only the provider-appropriate field is serialized on the ChatRequest:
  - `thinking_budget_tokens` — llama.cpp/local (ModeThinkTokens).
  - `reasoning_effort` — openai/gemini (ModeEffort).
  - `reasoning` object (`effort`) — openrouter (ModeObject).
  - `chat_template_kwargs.enable_thinking` — nvidia (ModeEnableThinking).
- A workload classified `WorkloadLocal` (via the shared `WorkloadClassifier`, the same
  classifier that drives budget and ICU) always overrides to `thinking_budget_tokens`,
  preserving the working local path even for cloud-slugged configs pointed at a local URL.
- Local think-token budget is derived at agent-build time in `resolveReasoningSpec`:
  `DefaultReasoningBudget(maxTokens)` = `max_tokens / 3` when no explicit budget is
  configured. Because `max_tokens` itself derives from serving context (`ctxLen / 3`,
  **local-only**), the budget tracks the launched context. Explicit per-model
  `reasoning_budget` overrides the derived value. No model-name heuristics.
- Cloud providers never receive a numeric think-token budget.

### 5. ICU (Inter-Call Underwriting)

- Tracks total token spend per session.
- Refunds on stream failures to prevent double-charging.
- Prerequisites are checked via `doPreflightCheck()` before each LLM call.

## III. Error Handling

- Budget exceeded: `PreFlightCheck` returns `PreFlightResult{Allowed: false, Reason: …}`; the loop
  surfaces it as a `budget exceeded: <reason>` error — caller must pause or fail. (There is no
  `ErrBudgetExceeded` sentinel.)
- Context resolution failure: local workloads always resolve a numeric fallback
  (`defaultLocalContextLength`) — never a typed error on the runtime path and never a
  cloud default. Cloud workloads with a published context too small for any viable prompt
  reserve (`publishedCtx ≤ minViablySmallContext`) return typed `ErrCapabilityImpossible`;
  all larger windows clamp and succeed.
- Output-cap 400s: converted to typed `OutputCapError` at the provider edge, never retried.
- Refund on already-refunded transaction: no-op (idempotent).

## IV. Configuration

- `ModelConfig.MaxTokens`, `ModelConfig.ContextBudget` in `registry.json`.
- `model_overrides` in `settings.yml`.
- No global defaults override per-model settings.
