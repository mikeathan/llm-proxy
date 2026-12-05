---
subsystem: mcp
last_updated: 2026-12-04
---

# Learnings — MCP integration (SPEC-008)

What was tried and what happened. Read before proposing an approach in this area; add a line when a run,
eval, audit or merged phase teaches something (newest last within each section). Format and rules:
[`README.md`](README.md).

## Dead ends — do not retry without new evidence

_None recorded yet._

## Root causes and fixes that held

- 2026-12-02 — Nodeherder's MCP server (`http://192.168.50.241/api/mcp`) offers one query tool whose arguments are device and metric names
  listed only in a text resource (`nodeherder://system-prompt`, about 6 KB). The model could not guess them. Fix: the client reads text
  resources as a guide tool (`mcp_guide__<server>`, `stacks/agents/mcpclient/guide.go`), checked live: the guide named "TV power socket".
  Look for resources before assuming a server's tools are self-describing. (ADR-0097)
- 2026-12-02 — MCP, source and panel tools are "general" tools, so `toolpolicy.KeptOnSmallWindow` drops them for a local model on a window
  under 16k tokens: a small-window chat cannot use them. Known limit, not changed (`backend/internal/core/assistant/toolpolicy/small_window.go`).
- 2026-12-02 — A Nodeherder socket reports only when its reading changes, so `time_scope: last_hour` can return `values: []` while
  `last_24_hours` has the last reading (17:01, 116 W). A panel piece that read "last hour" showed "nothing at data[0].values[0].value".
  Fix: `propose_panel` runs the draft once (`panels.Check`) and returns an excerpt of any empty answer, so the model corrects the scope;
  a piece may name its reading's `time` ("as of"). (ADR-0098, `stacks/agents/panels/panels.go`)
- 2026-12-02 — Jellyfin 12.4 at its root address returns its HTML web page with status 200, and the v0.157.0 Test called it "It answered".
  Jellyfin's API wants the header `Authorization: MediaBrowser Token="<key>"` (an API key from Dashboard → API Keys). The owner then
  typed endpoint paths into the value paths, because one address per source hid where an endpoint goes. Fix: a source is a base address
  plus named reads; an HTML answer is "a web page, not data"; a value path starting with `/` is refused. (ADR-0098)
- 2026-12-02 — A redraft of a saved panel took a new id (`tv-2`) and was added beside the old one. `propose_panel` now takes
  `replaces` and lists the saved panels in its description (kept under the 1024-byte description bound: `TestProposePanelTool_DescriptionFitsWithManyPanels`).
- 2026-12-03 — Panel buttons, `panel_tools` and OpenAPI reads were built without a live service (ADR-0099). Not verified: which description path
  Jellyfin, Immich and Pi-hole publish (`sources.SpecPaths`), and whether Pi-hole v6 publishes JSON (YAML is refused with "add reads by hand").
  Traps: `panelViews.stale` must clear the kept key after a press, or the card shows the view from before it; the press floor is keyed by
  panel id and button index, and `savePanels` forgets it (`stacks/agents/panel_actions.go`). `CleanText` keeps newlines, so service text
  sent to the capability panel goes through `oneLine` (`core/toolregistry/dynamic.go`).
- 2026-12-03 — "List all movies in jellyfin" (vertex, conv_20261203073509) failed because no saved read listed movies (`items` at `/Items`
  returns only the 4 library folders). The model chose sensibly among the reads, then tried `fetch_url` on the LAN address (401) and told the
  owner the source "doesn't support authentication", which was false. Not a model or prompt fault: a read is a fixed path by design
  (ADR-0098). The fix for the owner is a read such as `movies` at `/Items?IncludeItemTypes=Movie&Recursive=true&SortBy=SortName&EnableImages=false&EnableUserData=false`
  (not run against the server). An answer with no picked values is cut at 64 KB (`sources.maxRawBytes`). The tool now says the sign-in is
  sent and that a missing read is drafted, never fetched another way, and a redraft of a saved source adds reads instead of replacing them
  (ADR-0100, `Source.WithDraft`).
- 2026-12-03 — The `movies` read did not fix "list all movies" (vertex, conv_20261203161436 on Qwen 3.6 local, conv_20261203163101 on
  DeepSeek cloud). The drafted read kept `Fields=PrimaryImage,MediaSources` and named no values, so each movie carried its whole
  MediaStreams blob: the answer was about 74 KB, cut at 64 KB by `sources.ToolText` and then cut again by the agent's result cap (3000 chars
  head+tail on Qwen, "SYSTEM TRUNCATED 71020 CHARACTERS"; 11.7 K on DeepSeek, about 2 movies and no `TotalRecordCount`). The 64 KB bound
  means nothing against a 3 K cap, and neither marker says what to do next ("Use targeted tools" sent Qwen to the terminal). Qwen then
  curl'd the source host from the terminal (no sign-in, empty answer), tried `/tmp/jellyfin_movies.json` (refused by the jail, correctly;
  the next relative write landed in the workspace) and POSTed `AuthenticateByName` with `admin` and an empty password. In the first chat
  Qwen also drafted a source card unasked, primed by an earlier "draft a read" turn: `noReadFits` says *offer*, but
  `proposeSourceDescription` never says "only when the owner asks". The lean answer needs picked values with `[*]` (`Items[*].Name`,
  `Items[*].ProductionYear`, `TotalRecordCount`), which `pick` already supports. Built in v0.162.0 (ADR-0102): the source answer is fitted to the
  run's result cap in whole items with a note that says redraft with picked values and never fetch another way, and propose_source says
  "only when asked" with a list example. The terminal now refuses a command that names a saved service's host (ADR-0104; the owner chose that over an
  egress-proxy deny or no terminal network).
- 2026-12-03 (v0.161.0) **YAML API descriptions:** `gopkg.in/yaml.v3` ignores `json` struct tags and lower-cases field names, so a struct
  with only `json:"basePath"` silently misses `basePath` and `operationId`: give every field a `yaml` tag (`sources/discover.go`,
  `TestParseSpec_SwaggerYAML`). yaml.v3 decodes an unquoted `swagger: 2.0` into a string field fine. Decoding is heavy: 2 MiB took 319 ms and
  58 MB on an M4 (`BenchmarkParseSpec_YAML`), hence the 2 MiB YAML bound beside JSON's 8 MiB.
- 2026-12-03 (v0.161.0) **Typed button values** are checked against the MCP tool's own input schema (`panels.Action.CheckInputs`), at save
  and at press; a value refused at the press must not take the 5 s floor, or a typo makes the owner wait (`panelsPress` checks first).
- 2026-12-03 (vertex, owner's second look): the Jellyfin `movies` read was still saved with no picked values, so the fit worked as designed and the model's offer to redraft was right; the missing piece was only a draft with exact paths. A cut list now carries `pick_examples` (`Items[*].Name`, built from the first item's plain fields). Same day, the Garden humidity card showed "the answer has nothing at data[0].values[0].value" now and then: the panel's `time_scope` was `last_hour` and the sensor reports about hourly, so the list was empty when the last reading was over an hour old. Two fixes: widen the window in the saved panel (`last_24_hours`; `aggregation: last` still returns the newest), and `View.KeepReadings` so a refresh that finds nothing keeps the last good value with its own time. Saving a source or a panel is step-up, so an admin token cannot make either edit.
- 2026-12-03 (ADR-0105): the assistant could draft a replacement panel (`propose_panel` with `replaces`) or read (`propose_source`) but could not see that anything was wrong or what the owner had saved: the services report (ADR-0099) feeds the capability panel and the chips, not the model. `check_setup` is the one read-only tool for that, with the saved names in its description. Traps: a panel's read uses the stack's larger bound, so only a chat's own call may set or clear "needs_picks"; `ListTools` must never wait, so a panel being refreshed is "not read yet" (`TryLock`); an outcome is keyed by the read's cache key so an edit starts clean; a chat's result cap rides on the context, so a panel's read (also under `check_setup fresh` and a draft's check) must pass limit 0 explicitly (`WithResultChars(ctx, 0)` sets nothing and does not clear it); the core lists tools every step, so a status in a tool description breaks prompt caching mid-chat: names only. Nothing starts the offer unprompted.

- **2026-12-04 — "Want me to draft it?" in text is no offer.** On vertex (v0.163.0, conv_20261204105618) "list all movies on jellyfin" got the cut note with
  `pick_examples`; the model named the right fix and asked in a sentence, and the owner read that as the assistant doing nothing. The yes gate came from
  2026-12-03 (an unasked card), but a draft is only a card the owner reviews and saves. Built in v0.163.1 (ADR-0106): one `stacksdk.DraftFixRule` in the
  notes and the `propose_source` / `check_setup` descriptions; `propose_source`'s description had to change too (it said "draft only when asked"
  and would have outvoted the note) and had to stay under 1,024 bytes. Not run live yet. `stacks/agents` is its own module: test it with `GOWORK=off go test ./...`.

- **2026-12-04 — Picked lists of one source read lost their place.** The saved `movies` read on vertex (conv_20261204112347) picked `Items[*].Name`,
  `.ProductionYear`, `.CommunityRating`, `.RunTimeTicks`; the owner's test screen showed 99 titles, 99 years, 92 ratings, 93 runtimes (a service may leave out
  a key an item lacks, and `pick.Get` keeps an entry only for items that have it). The model saw the mismatch, retyped the data into files with `write_file`
  and python, and tried `rm` (a guardrail approval card): 116k prompt tokens, 135 s. Built in v0.163.2 (ADR-0102 amendment): `sources/rows.go` reads fields of
  one list as rows with `null` for a missing value, and a cut cuts whole rows (`fitList` used to cut only the longest of the parallel lists). `pick.Get` stays
  as it is. A panel reads without the chat's limit and walks `values[...]`, so its text keeps `values` whole and adds `rows`. The General profile (not
  `CoreRules`, pitfall 55) says never to copy a tool's answer into a file, script or the shell; `propose_source` says to keep a unit as the service has it (the
  saved read still labels ticks "Runtime (min)": the owner edits it). Byte budgets bit twice: `propose_source`'s description (1,024) and the first request of an
  8,192-token window (`request_size_test.go`). Not run live yet. `stacks/agents` test: `GOWORK=off go test ./...`.
- **2026-12-04 — a sentence in a tool note does not make a model draft.** vertex, v0.163.2 deployed: "list all films on jellyfin" with the cut note carrying
  `DraftFixRule` gave no `propose_source` call on Qwen3.6 (27 of 99 rows shown, then a question), deepseek-v4.1-flash (rows taken as the answer) or
  glm-5.3-flash (no answer in 4 min). Built the fixed step (`nextsteps/cutreads.go`) from the stack's own read state; the model is not asked. Traps:
  `toolregistry.cleanParts` rebuilds each part and dropped the new `Cut` flag until a test caught it (any new `ServicePart` field needs a line there);
  `stacks/agents` is built with `GOWORK=off`. Also: "add a garden humidity card" on Qwen3.6 sent `propose_panel` with the right path and no `target_name`, then
  fixed the arguments and wrote `values[0].value` (no `data[0]`), then told the owner the panel system cannot read Nodeherder; the failure now lists real paths
  (`pick.Similar`). Test prompts on vertex must have no side effect: "remind me at 5" set a real reminder (cancelled). The saved `movies` read shows
  RunTimeTicks as "Runtime (min)" (57428160000): the schema has no scale, so the owner edits the label or drops the field.
- **2026-12-04 (v0.164.0 live check on vertex) — a cut list still got tabulated from memory.** Merged #366 deployed (reports v0.163.3, commit b8ea1ddc). "list all films on jellyfin"
  (Qwen3.6, workspace-1, conv chk_a_1796394887056): `source__jellyfin` returned "27 of 99 items of rows"; the model called `propose_source` itself (so no fixed chip, by design) and also wrote a 26-row table of famous
  films that the alphabetical rows (D to F in the visible tail) cannot contain. The API's session history truncates a long tool message, so the exact rows could not be diffed: the claim rests on
  the order and titles. Tried: cap the cut list at 5 items (`maxCutSample`, ADR-0102 amendment); not yet run live. Other checks: "what can you do?" called `capabilities` with `area=tools` first,
  answered well; a system-info question used `top_processes` and `df`, no cut read, no chip. Chips travel as SSE and are not in `GET /admin/api/conversation/sessions/...`; a chat is driven with
  POST `/admin/api/conversation/message` (answers `running`, then poll the session). `/admin/api/sources/test` is step-up, so an admin token cannot see the full read.
- **2026-12-04 (v0.164.0) — what the build taught.** The 8K first-request test (`TestFirstChatRequest_FitsAnEightKWindow`) sits within 5 characters of its limit: a longer `capabilities`
  description failed it twice, so the description was cut to match the old one's length. The core tool list is 22,501 characters (30 tools) and the small-window mode already
  offers 15 (8,717), which is why on-demand schema loading was deferred (ADR-0107). `propose_source`'s description is also held by test (1,024 bytes; it was 1,022 before `divide`
  and 1,077 after the first wording). A `Field` is rebuilt in `Normalize` and in the frontend's `readsOf`: a new field is copied in both or the owner's value silently vanishes on save.
  vitest's `reads[0]!` is fine but `bodyOf(form).reads` is optional in the type: the build (`vue-tsc`) catches what the test run does not.
- **2026-12-04 (v0.164.1 live check on vertex) — the sample of five holds; the tool list is the pressure on Qwen's 16K window.** Qwen3.6 (served `--ctx-size 16384`), workspace-1, API-driven.
  "list all films on jellyfin": `source__jellyfin` returned "5 of 99 items", the model drafted the card at once and answered "99 movies" with the 5 real titles (Above & Below to Avatar: Fire and Ash), nothing from
  memory. A terminal `curl` to the Jellyfin host was refused naming `source__jellyfin`, and the model then used it. "what can you do?" called `capabilities area=tools` first and answered by area.
  "add a garden humidity card" ended in a card; the first `propose_panel` named the server (`nodeherder`) instead of its tool, `check_setup` showed the tool name and the second try passed.
  **Measured (the ADR-0107 follow-up):** a bare "hi" first request is 10,004 prompt tokens (`run.prompt_tokens` on the user message in the session history; a later step reports its cached part in `cached_tokens`),
  61% of 16,384. The prompt is about 3,650 characters (~1.2k tokens), so the tool schemas and the owner's MCP and source tools are ~8.8k tokens. Later steps: "what can you do?" 2 steps = 20,774, the garden card
  6 steps = 87,780 (about 14.6k a step, near the window). Per-profile tool sets, then on-demand schemas (ADR-0107), are now worth planning; nothing is built. Driving a chat: two chats at once in one workspace
  do not both run (the second left only the system message): run them one after the other.
- 2026-12-04 · A Jellyfin "films" panel (vertex) read `values[0]` in a number piece: that is the Title list, so raw JSON titles printed above the table. Number/status pieces now refuse a list or object and text refuses a list (`panels.composite`), so the draft check fails instead; tables and lists scroll inside `max-h-80`. The Min column still showed raw ticks because the `movies` read had no Divide by (set `600000000` on Runtime in Agents · Tools); a panel column has no divide of its own.
- 2026-12-04 · v0.168.0: the first watch form saved the picked value's *path* while the stack compared *labels*, so a watch saved only when both matched; fixed by tying a watch to the path (`fieldByPath`) with a rename test. An Undo with no identity could reverse another actor's change, so undo takes the change's time and only the latest change of an item. Put a feature where its subject is (Watch on the number, Undo in the notice), not in a housekeeping panel (ADR-0089).
- 2026-12-04 · v0.167.0 (ADR-0110): three traps. (1) A new field on a stack setting (`value_watches`, a read's `from`) must also be added to core's `models.AgentsConfig`, or a save through core drops it; the round-trip test catches it. (2) A shutdown flush that always writes raced TempDir cleanup in a core test: write at Stop only when a use is pending. (3) The ledger must never hold a key: strip `Auth.Sealed` before recording, and on undo keep the *current* sealed key only when auth kind, header and host are unchanged.
- 2026-12-04 · Divide + a "Show as" menu (v0.164.0–v0.165.0) was the wrong answer to Jellyfin's RunTimeTicks, and the menu did nothing on vertex. A runtime is a length of time: the owner wants 1h 29m by its size, for every unit, and no menu. Replaced by a field unit the service sends plus one formatter (ADR-0109, `units`). Trap: a saved field with unit `min` over ticks now reads as minutes; the owner sets `ticks` once. Reproduced the old save-and-reread in a Go test first: the server side worked, so the fault was the menu itself.
- 2026-12-04 · Correction to the entry above on a Jellyfin "films" panel: a number over a list is no longer a problem, it shows the list's length (ADR-0109); only status and text refuse a list. A sorted table must sort the whole list and by the raw number (a cell reads 1h 29m), so tables keep 500 rows, not 50, and carry `keys`.
- 2026-12-04 · v0.169.0 (ADR-0111): Portainer on https://IP:9443 failed with "could not be reached". Its self-made certificate names only `localhost` and `0.0.0.0`, so trusting it as an authority (RootCAs) still fails Go's name check; only a pin by SHA-256 works (`openssl s_client ... | openssl x509 -ext subjectAltName` shows the names). A failed handshake already carries the presented certificate (`*tls.CertificateVerificationError.UnverifiedCertificates`, through `url.Error`), so no insecure dial is needed to offer it. Traps: core's `models.HTTPSourceSetting` is a copy and silently dropped `cert_pem` until the round-trip test listed it; every `httptest.NewTLSServer` shares one certificate, so a second "other" certificate needs its own key (`selfSigned` in cert_test.go).
- 2026-12-04 · v0.170.0 (ADR-0112): `stackport.HTTP.Client` builds a fresh transport on every call, and source reads never closed theirs, so each read held a keep-alive socket and two goroutines for 90 s (test: `sources/idle_test.go`, a transport that counts `CloseIdleConnections`). Fixed with a deferred `CloseIdleConnections` in `Reader.send`; a keyed shared client was not built because no one measured the handshakes. Reads also try once more after a dropped connection or 502/503/504 only: 429 and 500 are answers (`retry_test.go`). A review of the ledger, usage, value-watch and panel caps found every one bounded; frontend polling already goes through `usePolling`/`useSharedPoll`.
- 2026-12-05 · v0.171.0 (ADR-0113–0115): five traps. (1) A new field on a stack setting (`Read.Method`/`Body`, `MCPServerSetting.CertPEM`) must be mirrored in core's `models.AgentsConfig` or a save drops it; `agents_settings_roundtrip_test.go` guards it. (2) The retry condition `a && b || c` retried a POST (hits=2); parenthesise: `repeatable() && (unreachable || (err == nil && 502/503/504))`. (3) `Forget` grew past complexity 12 when it also closed clients; a generic `dropMissing` helper fixed it. (4) A `<select>` added to the read editor broke a test asserting "no select" for the unit field; scope by data-test. (5) Pi-hole has no panel template (its value names are not in the repo; a guessed path shows a red card); Portainer's is sourced from docs.portainer.io/api/examples (Docker ContainerList, `[*].Id` counts containers, read path matched by pattern because the environment id is the owner's). Live checks 10, 14 and 17 are now tests against stand-ins (`live_checks_test.go`, the `PanelActions` double press, `sources.test.ts`); the real services were not run.
- 2026-12-05 · v0.174.0 (ADR-0118): **A panel refused the built-in `weather` tool, and the refusal sent the model to an IP-address service for the owner's town.** Read from the vertex chat `conv_20261205132249`: the model called `weather` (worked), drafted `propose_panel` with `tool: "weather"` (refused: "must be a tool of an MCP server or an HTTP source"), found no weather under `capabilities services`/`check_setup`, then `fetch_url` on ipapi.co and a `propose_source` with the owner's coordinates in the address. **Lesson:** a refusal that does not say what is allowed teaches the model to improvise; name the readable tools in it. Built: a closed in-stack list of core reads served through the Weather port (`stacks/agents/corereads.go`), added to `panelData` only (never `ListTools`: the chat has its own tool). **Two traps:** the Agents manifest's ports are pinned by `TestStack_ManifestIsValidAndItsPortsArePinned` and the app's `newAgentsRig` must give the port too (`checkPorts` refuses a missing one); tool descriptions are bound at 1,024 bytes and `propose_source` sat at 1,000, so new wording means trimming old.
- 2026-12-05 (found in the same chat, **not fixed**): (1) `check_setup {"kind":"source"}` with no name answers `no saved source ""` instead of listing the items of that kind. (2) A call reported "Not executed: an earlier tool call in the same step failed" was re-issued, and the stuck detector then injected "You already ran this exact command and it succeeded": a call that never ran is not a repeat. (3) An MCP server set to Ask is denied at once in an automation (`tool_exec.go` Channel == ChannelAutomation), so a scheduled run reaches only Allow servers. (4) `weather` is dropped on a small window (`toolpolicy/small_window.go`), so a small local model can neither read it nor draft a weather panel.
- 2026-12-05 · v0.174.0 (ADR-0118): **An always-available read must not gate a tool that costs bytes on every request.** The first build offered `propose_panel` whenever the weather could be read, which put about 3.25 KB (description 940 + schema 2,311 bytes) on every request of an owner with nothing connected; the owner refused it. The gate stays `readable(dataTools)` (servers and sources); `panelData` (which adds core reads) is used everywhere else. `propose_source` is the same kind of cost (996 + 1,616 bytes) and is offered whenever Sources is on: the larger target if per-request bytes matter.
- 2026-12-05 (vertex, Qwen4 35B at `--ctx-size 8192`, conv_20261205152718 / conv_20261205152958; fixed on PR #379): **a small-window chat lost `weather`, and the assistant said "ask the owner to enable it"**, then answered from wttr.in (the wrong town) in the second chat because it never called `capabilities`. Served at `--ctx-size 16384` the same ask called `weather` and worked (conv_20261205153826). Fixes: a tool the window fit or an agent profile hid now says so in the `capabilities` fix text (`narrowedFix`; `models.WithSmallWindow` is set by the agent that trimmed its tools), and the General profile says to call `capabilities` first when a connector is named. **Trap:** the General profile sits within ~20 characters of `TestFirstChatRequest_FitsAnEightKWindow`; one added sentence needed about 100 characters cut elsewhere. Also fixed: `TestFollowUp_ARealStackTimerFiresTheCoresRunByIDOnly` raced (the test moved its clock while the stack's timer goroutine read it); the clock is atomic.
