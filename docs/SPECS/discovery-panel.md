---
id: SPEC-003
title: Admin UI (formerly Discovery Panel)
version: "2.128"
status: stable
last_updated: 2026-12-12
constitution_references: []
related_specs: [SPEC-006, SPEC-007, SPEC-008]
supersedes:
---

# SPEC: Admin UI

## Changelog

- **2.129 (2026-12-15)** — **Panel cards read tidily, a part can be removed, and a chart can be read (plan `dashboard-cards-redesign`, P1 to P3; layout B, sections, is P4 and not built).** (a) `PanelPieces.vue` draws readings (numbers, statuses, short text) first in rows of 1 to 4 columns (5 and 6 are 3 + 2 and 3 + 3, never one alone), then charts, lists, tables and long text; each piece keeps its saved index for its watch and its sort (`domain/panels.ts` `displayOrder`, `statColumns`). A table shows 8 rows (5 in a small card, 3 in the smallest) with Show all / Show fewer, an empty cell is a dash and a long decimal is rounded to two places (a whole number such as a year is left alone). (b) While the board is being edited (`DASHBOARD_CARD_ARRANGE`, provided by `DashboardCardFrame`), each piece of a panel card shows one small remove button; it saves the panel without that piece at once (`PanelsService.change`, step-up, so the first press asks for the passphrase, which then holds for 5 minutes) and the notice carries Undo (`useUndoOffer.around`). It edits the panel itself, so the part leaves every board that shows it, and the card says so. A panel needs 1 to 8 pieces, so removing the last asks before deleting the panel. Value watches are keyed by source, read and field, not by position. (c) `PanelChart.vue` replaces the stretched-SVG chart: a rounded y axis with the unit (`niceTicks`), start, middle and end time labels, a light area, the end dot, a crosshair and a tooltip on hover, and on focus with the arrow keys, Home, End and Escape; the dot, crosshair and tooltip sit in the same box as the line, as shares of it (the old dot was placed against a box that also held the labels). No headline number repeats the last value. Tests: `PanelPieces`, `PanelChart`, `PanelCard` component tests, `domain/panels.test.ts`, `e2e/dashboard-cards.visual.spec.ts`.
- **2.128 (2026-12-13)** — **The composer's Goal button.** Beside **Automate** (and in the + menu on a phone) a **Goal** button asks `POST …/goal-draft` and opens Reminders with the new-goal form pre-filled with the owner's first words in the chat (SPEC-011 1.13). It is off with no saved chat, and while the draft is being read. (The front matter read 2.126 beside a 2.127 entry; it now matches.)
- **2.127 (2026-12-13)** — **A "needs you" line says which switch.** A tool the guardrails hide used to say "A guardrail setting turns this off" and link to Guardrails whatever the cause. `GuardrailEngine.ToolOffCause` names the one switch (Communication, Agent network access, search tier, search provider, host network) and `guardrailOffText` words it for the screen; `fix_to` gains `search` (Settings, Search) and `security` (Settings, Sandboxing) and the search-tier line has no link (it is allowed when the assistant asks). The capabilities tool and `draft_setup` refusals use the same words. Tests: `TestToolOffCause_*`, `TestGuardrailOffText_*`, `capabilities.test.ts`.
- **2.126 (2026-12-12)** — **The capabilities sheet, the composer's Automate button and a scene Top view.** *What I can do here*: the find box also matches an area's name and summary (and then shows all its lines); a quiet "N need you · Show" line beside the "worth a look" line lists the lines that wait on the owner with their fix links (only in the sheet, never on the home); the header also counts what is off; an "Asked for, not set up" entry whose tool can be turned on from a screen carries that screen's link (`asked[].fix_to`, never the owner's words). Web search, Read a page and Recall offer two sentences each. The composer's **Automate** button (also in the + menu) asks `POST …/automation-draft` and opens the new-automation form with the draft; it is off for a chat whose last turn failed, with the reason. A live scene has a **Top view** button (shown with the zoom buttons).
- **2.125 (2026-12-12)** — **UI for the reported tokens, the attention glance and a few mobile fixes.** An automation run shows what its provider reported (`tokens` on the history entry, SPEC-007 1.29): a "Tokens" cell in the run details ("1.5K in · 100 out · 900 cached"), the total on a phone row, and a Tokens column in History only once some run reported any (nothing is drawn for a run that reported none, never an estimate). `/reminders` shows one muted line while a mute runs or messages are held (SPEC-009 1.24), the section "Memory & reminders" is "Memory, reminders & attention", a reminder row names the in-app channel "Web UI" (`channelName`), and the slash helper aligns command names in one column.
- **2.124 (2026-12-10, v0.200.1)** — **One item open beside a list, on a desktop.** *Settings → Agents* (from `lg`) and *Agents · Tools · HTTP sources* (from `md`) open an
  item whenever none is open, as Models keeps a provider open: the default agent for chats, else the first; the first source, unless the address names one that exists.
  It reopens after a delete or a given-up draft. Opening only reads, so it is never an edit; the newest choice wins over a fetch still in flight; and the Agents section
  fetches only while it is the visible Settings tab. The agent list is a bordered rail. A phone starts on the list and shows one pane at a time.
- **2.123 (2026-12-09)** — **Settings on a phone, one quiet save model, and Backup (plan `service-review-backlog`, phases 8–11; ADR-0130).** (1) *Settings on a phone* (below `sm`): `/settings` is the list of sections, grouped as the tabs are (a group of one section has no heading), each row a link of at least 44 px; `/settings/<section>` is that section alone, titled with its name, with a **‹ Settings** link back and no tab rows; Restart backend is on the list only. Edits survive moving between the list and a section. Wider screens keep the tabs. (2) *One save model:* the Discard / Save row of every editable section (Settings, a workspace's settings, Models) shows only while there is something to save, a save runs or a save failed; while it shows it sticks to the bottom of the screen (above the bottom tabs below `lg`), and on a phone it holds the two buttons only (the page title says Unsaved changes). The system log level is part of the General draft: choosing a level is an unsaved edit, Save sends it, Discard drops it (Activity's log viewer still changes it on the spot). (3) *Backup* (Settings · Storage & logging, after What is stored): one line ("A copy of your settings, conversations and memory. API keys and sign-in are never in it."), what it holds and leaves out behind the (i), **Download backup** and **Restore from file…**. Both ask for the passphrase again (Constitution I.4 step-up); a restore asks first, uploads, and the server checks it, then the page restarts the backend and reloads when it is back. While a checked upload waits for a restart, one line says so with **Restart now** and **Cancel restore**. A refusal says the server's fixed reason (not a backup, made by a newer version, a file a backup never holds, a damaged database, too large); closing the passphrase dialog says nothing. Storage lists the restore folders as one row, "Restore from a backup".
- **2.122 (2026-12-09)** — **Review backlog (plan `service-review-backlog`).** (1) *Models:* one **Add a model**, in the page head, in the same place on every pane. It starts from the pane on screen: a cloud provider is chosen (with its key when it has only one; disabled while it has none), else a local model. The provider pane's own header button is gone; a key's group has its own Add a model only when the provider has two keys or more, where it picks that key. (2) *Storage:* a stack titles its files in plain words (`Manifest.StorageTitles` in `stacks/sdk`, optional, each key a file `Storage` lists, checked by `Validate`); the row shows the title and the file name under it in small mono text (`storageFileName`). A file with no title still shows its file name. (3) *First paint:* before the service's state and the page's code arrive, the content area shows the shared `LoadingState` placeholder (`data-test="page-loading"`) instead of the word "loading…", and so does an empty router view. (4) *Baselines:* screenshot baselines for Dashboard (Home, Network), Assistant (a chat), Automations (phone list, desktop list, a result) and Activity, at both widths.
- **2.121 (2026-12-09)** — **Restart waits for the backend; dialogs keep Tab inside.** `GET /admin/api/health` (signed in) pings the database and answers `200 {"status":"ok"}` or `503`. After **Restart backend**, Settings waits for the old process to stop, polls the health route every second for up to 90 s (a `401` also counts as back), then reloads the page, or shows a toast that the backend did not come back (`utils/system/waitForRestart.ts`). The nine `aria-modal` dialogs and sheets wrap Tab and Shift+Tab inside themselves (`utils/ui/keepFocusInside.ts`).
- **2.120 (2026-12-09)** — **A model answer cannot load images from other servers; Restart shuts down cleanly.** A markdown image whose address is on another server is shown as a link named by its alt text and host (`renderMarkdown.ts`), and the admin CSP adds `img-src 'self' data: blob:`. A web page the agent reads could otherwise make it answer with an image whose address carries a secret, which the browser would fetch as soon as the answer appeared. Images from this server still render. **Restart backend** now runs the normal shutdown (runs drain, counters flush, model servers stop, the database closes) before exiting with code 75. Wipe out still exits at once, because the folder it would flush into is gone. three.js is no longer in the first page load: it loads when a scene is drawn or exported.
- **2.119 (2026-12-09)** — **A reply cut by the output cap is one answer live as well as on reload.** The backend emits the length-continuation note as a message event after the cut fragment; the chat keeps the turn open on it and joins the fragments exactly as written.
- **2.118 (2026-12-09)** — **Animated 2D artwork is taught only when asked (ADR-0129 amendment).** A request that puts an animation word beside an art word (or "animate it" after an `svg` answer, or an edit of a moving svg) adds a ~400-character `AnimationNote` to the model's copy of the message (never persisted): one `svg` block, motion with SMIL or CSS keyframes, no script or outside files, no GIF or video. A 3D scene context (words, a scene answer or the scene switch) takes over, so the two notes never share a message; an svg answer is recognised by its `<svg` markup, whatever the fence word. Other messages are unchanged.
- **2.117 (2026-12-09)** — **A reply cut by the output cap is one answer in the chat, and the 3D scene switch moves.** A final answer the model carried on after the length-continuation note is joined into one answer (a `scene` fence split across the cut now draws); other control notes still separate attempts. The "3D scene" switch is no longer a composer chip: it is the run-settings toggle only, and the settings button reads "<agent> · 3D" while it is on.
- **2.116 (2026-12-09)** — **A scene can say more, taught only when asked (ADR-0129).** A "3D scene" chip in the composer (and a toggle in run settings) sends `use_scene`; with the chip on, a request that says `3d`/`scene`/`.scene.json`, or a conversation whose last assistant message holds a `scene` fence, the model's copy of the last user message gains a 644-character note naming groups, text labels, paths, extrude/lathe/tube builders and charts (never persisted). A scene validates all of these (depth 3, 50 labels, 64 points, 50 chart values). A canvas saves to the workspace and exports as PNG, GLB, OBJ, STL or its source. Bloom (glow on a background) and ambient occlusion run on the still picture, bloom also on an expanded view; never inline.
- **2.115 (2026-12-09)** — **A scene is lit and shaded (ADR-0128).** Every scene gets tone mapping, a reflection environment made in the browser, a sky/floor light and one shadow-casting key light, soft shadows on a shadow-only ground, rounded box edges and finer curves (coarse again from 60 solids). A model may add per solid `material` (`matte|glossy|metal|glass|glow`; none is satin) and `opacity` (0.1 to 1), and per scene `lighting` (`studio|sunset|night`) and `ground` (`false` for things in space); usual names are tolerated, anything else falls back. The General profile line grew 161 characters.
- **2.114 (2026-12-09)** — **A 3D scene is live (ADR-0127).** A scene on screen turns slowly and is dragged to orbit (mouse, touch, pen); it draws on a pool of at most 2 WebGL contexts, pauses off screen, and is the still picture otherwise (cards, previews, Pin, other scenes). A scene is drawn on the card's surface, not on white, unless it names a `background`; the picture is 1040x650 and fills the card. Download saves the live view as it is. The Turn buttons turn the live view. A solid can move: scene fields `spin` ([x,y,z] degrees per second) and `orbit` (degrees per second round the vertical axis through the origin), clamped to 360, are in the contract and the prompt; a live view animates them (never under reduced motion), and the still picture is the start pose.
- **2.113 (2026-12-08, v0.188.0)** — **Canvases: pictures, diagrams and 3D in the answer, the file viewer and a dashboard card (ADR-0124).** (a) An answer draws a complete `svg`, `mermaid` or `scene` fence (or an xml/html fence holding an `<svg`) as an image between its prose; a block still streaming stays code; reasoning and reports keep code. (b) The workspace file viewer shows raster images from `GET /admin/api/dispatcher/workspaces/{ws}/files/{file}?raw=1` (a fixed extension table, `nosniff`, sandboxed; any other type 415 before the file is read) and never loads one as text; .svg, .mmd/.mermaid and .scene.json open as their picture with a Preview / Edit switch that follows unsaved text. (c) A canvas in an answer has **Pin to dashboard** (reads Pinned only after it worked), Download and, for a scene, turn buttons; it writes `canvases/<key>.<ext>` to the chat's workspace and adds a `canvas-<key>` card to Home carrying `canvas: {kind, title, workspace, path}` (the layout keeps the reference, at most 8, validated by `core/dashboard`); an open dashboard reads the layout again after a pin. (d) A scene is JSON (the list may be `objects`, a bare array, `shapes`/`elements`/`items`/`meshes`/`entities`, or inside a `scene` wrapper; fixed shapes (an object with no known shape is left out, the rest are drawn; none known refuses the scene; the shape words and the prompt line come from `prompts/scene_contract.json`, ADR-0125), clamped numbers, a crowded scene (12 or more solids) is framed on the solids within 3 times the middle solid's reach and says how many were left outside, at most 200 objects) drawn to a PNG by one shared three.js renderer; Mermaid and three.js load on first use. Tests: `utils/canvas/*`, `canvasView.component.test.ts`, `domain/canvas.test.ts`, Go `TestReadWorkspaceFile_RawImage`, `TestPut_CanvasCards`, `e2e/assistant-canvas.visual.spec.ts`.
- **2.112 (2026-12-05, v0.176.0)** — **More ways to ask, program totals, one next step (hardening plan).** (a) `top_processes` also returns `most_memory_by_program` (processes added by name, ADR-0103 amendment); the JSON is compact and lists 9 rows of each list within the 3000-character cap (ten before). (b) Read-only lines carry fixed extra sentences (`capabilities/hints.go`): processes, weather, host check, radio, and a weekly-review sentence on Reminders that names only the sources shown; a sentence naming a second tool needs that tool shown. (c) After a process list the chat may offer "Is this normal for my computer?" (`processes_normal`, fixed words, no process name). (d) On the quiet home the "N more to try" fold sits beside its line, so the 1280x720 fit holds with three lines in an area. (e) **Panel cards adapt to the reading** (`domain/panels.ts`, `PanelPieces.vue`), in fixed code inside the six kinds, so a draft and `propose_panel` cost no more: numbers group thousands, a percent has a thin meter, a list of plain numbers has bars scaled to the largest, table columns of numbers right-align, a chart is framed so it can be read (highest and lowest value at its edges with the unit, first and last time beneath, the last value marked; a lone point is a number, not an empty line; no x labels when x is only the point number), a text that is exactly an ISO time reads as how long ago, and a time (text, table cell, list item, status, chart axis) that is exactly an ISO time reads as "2 Dec, 09:30" with the year only when it is not this one, the full time on hover (display only: a table sorts on the text it was given); text over 280 characters folds behind Show all (longer text takes the card's full width). Shaping is computed once per view, never per cell.

- **2.111 (2026-12-05, v0.173.0)** — **One bar on a wide screen (audit 2026-11-26, N8).** (a) From the desktop breakpoint a workspace page's section links (Files, Assistant, Memory, Playbooks, Heartbeat, Settings) sit in the app header's strip, where the breadcrumb was (the breadcrumb stays for screen readers); the page's own row remains only where it has something to hold, so the Assistant page is one bar high and its chat gets the row back (`lg:h-[calc(100dvh-6rem)]`). Below the breakpoint the links keep their row under the header. One place owns it (`useHeaderSections`: the header offers the target, `WorkspaceHeader` teleports into it). (b) The Assistant section has no **Monitor** button; the header's run pill lists what runs. Other sections keep it. (c) The header's **Ask the agent…** field is absent on a phone and a tablet, whose tab bar has the Assistant: one door each. (d) The empty-chat home with seven capability areas fits 1280x720 whichever area is open (it was 14 px too tall). Checked by `e2e/assistant-header.visual.spec.ts` and `e2e/assistant-capabilities.visual.spec.ts`.
- **2.110 (2026-12-05, v0.172.0)** — **Calmer assistant leftovers, a Weather card and snooze.** (a) A chat whose last turn failed is tagged **Failed** in the conversation list (derived from the stored last message; the list re-reads when a run ends). (b) A failed turn offers **Try again** and **Try another model…** (a select that leaves out the model the turn ran on). (c) A turn that saved a memory offers **Undo** for the entries it created only; a save that merged into an older entry keeps the "remove it in the Memory panel" hint. (d) A scheduled reminder's row has a **Snooze** select (10 minutes, 1 hour, 3 hours, tomorrow; SPEC-011 1.8). (e) The dashboard has a **Weather** card (host card, 4 columns): the next hours at the saved place, fixed words when it is not set up, has no key, is refused or is unreachable (ADR-0116). (f) The Assistant page no longer has a close button; the ask panel keeps it. (g) The capabilities panel's Web area lists the weather tool ("Weather at my place").
- **2.109 (2026-12-04, v0.164.0)** — **The capabilities tool answers by area; a failing panel card offers Fix in its settings; the source form has Divide by (ADR-0107, ADR-0108, SPEC-008 2.11).** (1) `capabilities` with no argument returns one line for each area (id, title, ready / need the owner / not available counts); `area=<id>` returns that area's lines (with the granted folders for `files` and the scan profiles for `network`), the owner's services being `services` and the drafts `build`; `area=tools` is the flat list of every tool, scan profiles and granted folders, and the fallback when the panel cannot be built. The panel is cut to the tools the chat is shown. (2) The dashboard panel card shows **Fix with the assistant** only inside its Settings form, beside Delete, only while a piece shows a problem (not a kept reading) and a workspace is known; it opens the ask panel with one sentence in the message box (the panel's id and cleaned title, no problem text), never sent for the owner. The same button sits on an HTTP source row of Agents · Tools, under the test result, only after that row's test failed (`AgentSources.component.test.ts`). A stopped MCP server card has "Ask the assistant" instead (it cannot change a server, and says so): `McpServerCard.component.test.ts`. (3) Each value of a source read has a "Divide by" box beside its unit. Tests: `PanelCard.component.test.ts`, `AskPanel.component.test.ts`, `SourceForm.component.test.ts`.
- **2.108 (2026-12-04, v0.164.0)** — **A cut source read gets a fixed next step (ADR-0106 amendment, ADR-0095).** After a chat read an HTTP source's saved read and the answer was too large for the chat, one chip per source ("Make <read> fit the chat": "Redraft my <source> source's <read> read so it picks only the values my last question needs.") is written by code from the two saved names (`nextsteps.cutSteps`), not picked by the model, and replaces `source_new_read` for that chat. It is offered only when the read was made in the chat, `propose_source` is offered and did not run; it stays when the pick call fails or times out and is dropped on Stop or the next message. No frontend change: it travels in the same next-steps event.
- **2.107 (2026-12-03, v0.162.0)** — **"What is using my CPU and memory?" has a tool (ADR-0103).** `top_processes` (system category, read-only, `core/tools/processtool`, `platform/metrics/processes.go`) reads the whole process table twice one second apart, only when called, and answers the machine's CPU (all cores), memory and swap, and the processes using the most memory and the most CPU (at most 10 each, fewer to fit the call's result cap with `proxy.FitCount`), each by short name and id, never its command line; names are cleaned, at most 64 characters, fenced as this computer's data; processes it could not read are counted. Attended chat only (hidden in an unattended run and a connector chat), dropped on a small window like `draft_setup`. The capability panel lists it under This computer ("See what uses CPU and memory", try "What is using my memory?"); next steps: it is about `topicComputer`, and the action `top_processes` ("What is using CPU and memory?") may follow a computer topic. Tests: `metrics/processes_test.go`, `processtool/processtool_test.go`; `TestFirstChatRequest_FitsAnEightKWindow` holds the 8K first request.
- **2.106 (2026-12-03, v0.161.0)** — **The capability panel's areas come from the tool catalog, its suggestions from the owner's own data, and the empty chat opens minimal (ADR-0101).**
  (1) *Areas from the catalog* (`capabilities/panel.go`): each line's area is its first tool's catalog category (`categoryArea`), with
  `toolArea` for `host_check`, `agent_secrets_check` (This computer) and `fetch_url` (The web). New areas: Memory, Newsroom, The web,
  Messages, Terminal, besides Network, Files, This computer and Reminders (now with List and Cancel). Every catalog tool is on a line or in
  `notOnPanel` with a reason (`catalog_test.go`). An area whose lines are all off with no place to fix them is left out. (2) *The owner's
  data* (`capabilities/owner_data.go`, read by `app/capability_owner_data.go` on the panel's request): `more` is now `[{say, note}]`; a new
  device (`netaudit.NewDeviceIsNews`, the test behind the new-device finding and the Devices card, exported for this; with an IPv4
  address, 3 at most, none before the inventory's baseline) gives "Scan <address>" with its name and "first seen <day>" as the note; a granted folder gives "What is in <path>?"; the latest audit's new open findings
  (`findingsview.Latest`, `Report.NewOpen`) give "Explain the N new findings …". A name is never in `say` (ADR-0096). (3) `look`: up to
  three things worth a look, an automation whose latest run failed in 7 days (`to: automations`), the new findings, the new devices.
  An automation's latest outcome is read by `WorkspaceManager.LastRunOutcomes`, which skips the run event logs. A
  connector's `/can` leaves out `look` and every `more`; the chat's own `/can` lists `look` and `more` without notes. (4) *Home*
  (`AssistantHome`): a centred 720px column, its top fixed at 10vh, with the heading, the quiet line "N things worth a look · Show"
  (`CapabilityLook`), and one row of plain area names (no outline; the open one underlined; an amber dot where a line waits on the owner);
  one area opens beneath it, quiet (`CapabilityItems quiet`: no "Says" and no Ready tag, off lines folded into "N more is off · …"); the
  magnifier opens the sheet. The phone shows the heading, the quiet line and the button (no count). (5) *Sheet*: every area starts closed,
  with its ready count and a dot; the area's summary shows when it opens; the quiet line sits above the areas. Cost: one `state.json`
  (≤30 runs), the inventory file and the latest findings view per panel read; no model call, no polling. Tests: `catalog_test.go`,
  `capability_owner_data_test.go`, `findingsview/latest_test.go`, `capability_handlers_test.go`; `CapabilityItems`,
  `CapabilitySheet` (with `AssistantHome`) component tests; visual `assistant-capabilities` (centred column, heading stays put, the
  three laptop fits with Network open, the phone sheet's notes).
- **2.105 (2026-12-03, v0.161.0)** — **The Feature Builder is easier to find: a Build area, a find box and lines that open; buttons that ask for a value (ADR-0099 amendment, SPEC-008 2.5).**
  (1) *Build with the assistant*, the first area of the capability panel (`capabilities/build.go`): "Set up an automation" (`draft_setup`, with
  examples only for tools an unattended run of the workspace is offered, the same offers `draft_setup` checks: `Facts.Unattended`), "Make a dashboard panel" (`propose_panel`, with examples naming up to two ready services a panel may
  read) and "Connect a service (HTTP source)" (`propose_source`). A line is ready only when the chat is shown its tool; otherwise it links to
  Agents · Tools. The capability panel is not part of any prompt (only `/can`'s reply). `propose_panel`'s schema and description grow by about 380 bytes for `inputs` (SPEC-008 2.5), only where panels are offered. (2) The sheet opens Build and
  the first area that waits on the owner. A find box filters every line (label, sentence, detail, fix, further sentences), opens the matching
  areas and unfolds their lines; "Nothing matches" when none do; it is cleared when the sheet closes. A line's further sentences and detail
  start folded behind "N more to try" or "Details" (`aria-expanded`); folded content is not in the page, so Tab never reaches it. (3) The roomy
  home shows six cards, three columns from `lg`, with tighter cards; under 740px tall the hint line is left out, so it still fits 1280x720.
  (4) A sheet opened while the home screen's read is on its way shares that read (`useCapabilityPanel`). (5) A panel button that asks for
  values opens a small form under the buttons (Next, Cancel, Escape); the confirmation shows the call with the values; the draft card says
  "asks you for: …". Tests: `build_test.go`, `inputs_test.go`, `actions_test.go`, `discover_test.go`, `agents_settings_roundtrip_test.go`;
  `CapabilitySheet`, `CapabilityItems`, `useCapabilityPanel`, `PanelActions`, `PanelDraftCard` tests; `e2e/assistant-capabilities.visual.spec.ts`
  (six areas, Build open on a phone, the 1280x720 fit).
- **2.104 (2026-12-03, v0.160.0)** — **Next steps after the owner's services, and panel cards that start as wide as what they show (ADR-0100, SPEC-008 2.4).**
  (1) *Next steps.* A chat that used an HTTP source or an MCP server is followed by steps: read another of the source's saved reads (never the
  read just made), draft a new read for it (`propose_source`), put it on a panel (`propose_panel`, when a panel can read it), and "What else
  can <server> do?". The chips name only the saved names the model was shown (`nextsteps/services.go`). (2) *Panel card width.* A panel's card is
  placed on Home, and offered in Add card, at a width from what it shows (`domain/panels.panelCardCols`): one reading 3 columns, two 4, up to
  four 6, more 8, buttons as one reading; a list, chart or table 6, a table of more than 3 columns 8. Cards already placed keep the owner's
  width (Edit, then S, M, M+, L or Full on the card). (3) *Narrow panel card.* Under 300 px the footer drops how often it reads, and Refresh and Settings are named icons.
  Tests: `nextsteps/services_test.go`, `assistant/next_steps_test.go`, `domain/panels.test.ts`, `PanelCard.component.test.ts`.
- **2.103 (2026-12-03, v0.159.0)** — **Panel buttons, a per-tool panel switch, Find reads, and your services on the capability panel (ADR-0099, SPEC-008 2.3).**
  (1) *Panel buttons* (`PanelActions.vue` on `PanelCard.vue`). Each button first shows a confirm dialog with the exact tool and arguments (`argsText`).
  The server then asks for the passphrase, and the answer is shown as one line of text. The card is then read again. A closed passphrase dialog shows nothing.
  The draft card (`PanelDraftCard.vue`) lists each drafted button with the call it would run.
  (2) *Panels may read it* (`McpServerCard.vue`). A checkbox on each offered tool (not `guide`) of a server set to Ask. `useMcpServers.setPanelRead` saves
  `panel_tools` (passphrase). Every other write of the card sends the current `panel_tools`, so a change elsewhere keeps them.
  (3) *Find reads* (`SourceDiscover.vue` in `SourceForm.vue`). There is an optional description path and a button that works when Test can.
  It lists what was found with counts of operations that need a value or were cut, a filter above 8, and checkboxes up to the form's room.
  **Add n reads** puts them in the form (`domain/sources.addCandidates`: the blank read gives way, the same path is not added twice, a taken name gets `-2`).
  (4) *Your services* on the capability panel. An area with one line per MCP server and HTTP source. A ready line shows further sentences
  (`CapabilityItem.more`) as buttons that fill the message box. A line that needs fixing links to **Open Agents · Tools** (`fix_to: agent_tools`); a tool a guardrail hides says which switch (`guardrailOffText`) and links to Guardrails, Search or Sandboxing (`fix_to: guardrails | search | security`).
  (5) The agent watch says a press as "You pressed a panel button that ran X", from "the dashboard · panel id".
  Tests: `PanelActions`, `PanelCard`, `PanelDraftCard`, `McpServerCard`, `useMcpServers`, `SourceDiscover`, `domain/sources`, `CapabilityItems`, `agentWatch`.
- **2.102 (2026-12-02, v0.158.0)** — **Sources are services with reads; panels can be replaced and set from their card (ADR-0098, SPEC-008 2.2).**
  (1) *Source form* (`SourceForm.vue`, `SourceReadEditor.vue`).
  - The address is the service's base. Reads are listed under it, each with a name, a path, its own **Test this read**, and values to pick out.
  - A test shows the answer as a tree (`AnswerTree.vue`). A click on a value adds it, labelled from its key (`domain/sources.ts`).
  - A test with every value missing shows **Check** (warning), not **Read**.
  - Testing an edit with the key box empty uses the stored key.
  - The list shows each read with its own Test. A source with no reads, saved before v0.158.0, says to edit it.
  (2) *Source draft card* (`SourceDraftCard.vue`, `useSourceDrafts`, kind `source_draft`). It shows the name, the base address in full and the reads. **Set it up** hands the draft to Agents · Tools in this tab only (`useSourceDraftHandoff`), and the form opens filled in. The card holds no key.
  (3) *Panel draft card.*
  - A draft that replaces a saved panel says so, and its button is **Replace**: a step-up PUT, so the card keeps its place.
  - An added card is frozen. A later, different draft of the same panel gets a card of its own (`usePanelDrafts`).
  (4) *Panel card* (`PanelCard.vue`).
  - Its footer reads "Updated <relative time> · <refresh> · Refresh · Settings". Refresh asks for `fresh=1`.
  - Settings offers the refresh (when I open it, 1 min, 5 min, 15 min, 1 h), saved as a step-up PUT, and **Delete panel**. Deleting asks first, then removes the panel and its card from every board (`DASHBOARD_PANEL_ACTIONS`, `removeCardEverywhere`).
  - A piece with a `time` path shows "as of <relative time>". The card checks every 30 s whether its panel is due (`usePanelView`), so a manual panel is read only when shown and on Refresh.
  Tests: `SourceForm.component.test.ts`, `PanelCard.component.test.ts`, `PanelDraftCard.component.test.ts`, `useSourceDrafts.test.ts`, `usePanelDrafts.test.ts`, `domain/sources.test.ts`, `domain/panels.test.ts`, `domain/dashboard.test.ts`.
- **2.101 (2026-12-02, v0.157.0)** — **HTTP sources and dashboard panels (ADR-0097, SPEC-008 2.1).** (1) *Agents · Tools* gains two sections
  under the MCP servers: **HTTP sources** (add, edit, test, turn off, remove; the test shows the values picked out and the start of the
  answer; the key box is empty on an edit and keeps the stored key) and **Panels** (listed with their tools; Put on Home and Remove). Every
  write, test and preview asks for the passphrase through the shared client. (2) *Panel cards.* A saved panel is a dashboard card
  `panel-<id>` (source Agents, 6 columns), drawn by one renderer (`components/panels/PanelPieces.vue`) as text, numbers, a table and an
  SVG line, never HTML; a piece that failed says why in its place. It reads `GET /admin/api/panels/data` every 30 s while on screen and
  the tab is in front (`usePolling`). `reconcile` keeps `panel-*` cards it has no definition for, so a layout read before the panel list
  is never saved without them; a card whose panel was removed says so. Saved panels are offered in Add card. (3) *Chat.* A `tool_card`
  event of kind `panel_draft` is a card above the message box (`PanelDraftCard.vue`, kept per conversation like the automation draft):
  the pieces, their tools and each call's exact arguments as text, **Preview** (reads once, saves nothing), **Add to Home** (saves the panel, then puts its card on
  Home) and Not now. Other card kinds and data that is not a panel are dropped.
- **2.100 (2026-12-02, v0.156.0)** — **"Change it" on a draft, an automation's tool limit survives an edit (and lifting it asks for
  the passphrase), the capabilities tool answers for the chat, offers survive a reload, and device names show on screen.** (1) *Change it.* The draft card (2.90) has a third button, "Change it", between Save and Not now. It hands the
  draft's own checked fields to the new-automation form through a one-shot in-memory store (`useDraftHandoff`; the route carries only a
  key, `/automations/new?workspace=…&draft=…`, never the task text) and the form opens with the workspace, the name, the schedule and the
  task (as a new task file, `<name>.md`) filled in, the draft's tools shown in the review as "May use" and sent as `allowed_tools` on
  Create. Nothing is saved until the owner presses Create. A reload loses the key and the form opens blank, as a reload loses the card.
  Test: `e2e/assistant-draft-card.visual.spec.ts`. (2) *Tool limit kept.* `GET /admin/api/dispatcher/automations` now returns
  `allowed_tools`, and the automation form keeps it (and `recording_ref`) through an edit: an update replaces the whole automation, so
  an automation saved from a draft was allowed every tool after its first edit, and an edit cleared its recording. The form shows the
  limit in the review ("May use") and does not edit it. (3) *What the chat is shown.* The `capabilities` tool now lists what this
  chat's model is shown (the agent hands it the same list each turn uses, after the allow list, the guardrails, the agent profile and
  the small-window fit; `models.WithShownTools`): a registry tool the chat does not show reads "not available" with where the
  guardrail switch is, or "Not available in this chat."; a tool from outside the registry the chat is shown (an MCP server, a stack,
  `delegate`) is listed as available by name with a fixed summary (never its own description, which may be an MCP server's text).
  (4) *Lifting a tool limit asks for the passphrase.* `PUT …/automations/{name}` that removes an automation's `allowed_tools` or adds
  a tool to it answers 403 `reauth_required` without a fresh passphrase (checked under the config lock against the stored automation);
  keeping or narrowing the list, or an automation with none, asks nothing. The form shows the limit in Model & access with "Let it use
  every tool" (and "Keep the limit" to undo before saving); the app's passphrase dialog opens on save and the request is sent again.
  (5) *Offers survive a reload.* Next-step chips, setup cards and draft cards (with their saved state) and every "Not now" are kept in
  this browser (`useOfferState` over `usePersistedState`, keys `assistant.next-steps`, `assistant.setup-cards`,
  `assistant.draft-cards` and the two `-dismissed` lists; capped at 30 conversations, 30 setup cards, 20 drafts, 100 dismissals;
  anything that does not parse is dropped). A saved draft reads saved after a reload. The "Finding next steps…" wait is not kept.
  (6) *Device names on screen* (ADR-0096): an answer shows the owner's name for a device after the first mention of its address,
  muted, from the device inventory (`useChatDeviceLabels`, read at most every 5 minutes; `labelAddresses` on the rendered HTML,
  escaped, never in code). The model, the stored chat and copies keep the address alone. Test:
  `e2e/assistant-device-labels.visual.spec.ts`. Outside an agent run the tool keeps the registry's own view.
- **2.99 (2026-12-02, v0.155.0)** — **Next steps scroll into view, the log names the kept actions, and more chats get steps.** Live check of
  2.98 on vertex (conv_20261202111317): the log said `picks 2 kept 2 dropped []` after "What did the last network audit find?", but the
  owner saw one chip: the chat followed new content only when the turns, the reasoning or the thinking flag changed, so steps that came
  seconds after the answer stayed below the fold (the phone showed the first one). (1) *Scroll.* `ChatMessages.vue` watches the steps, the
  wait and `loading` and follows them down while the reader is at the bottom (a reader scrolled up stays put); the chips sit 12 px
  closer to the answer (`NextSteps.vue`, `-mt-3`). Test: `e2e/assistant-next-steps.visual.spec.ts` (steps on a later stream under a
  long answer). (2) *Log.* "next steps picked" carries `kept` as the action id of each step offered (`Picked.Kept`), not a count; still no
  value the model wrote. (3) *More steps, all fixed sentences.* New capability tools: `get_network_info` (network), `list_directory`
  (workspace files and folders; `read_file` stays out, it runs in many chats about something else), `radio_digest` (radio),
  `schedule_reminder`/`list_reminders` (reminders), `newsroom_follow`/`newsroom_watches` (news). New actions: `scan_network` ("Scan my
  network for devices"), `granted_folders` ("What is in my granted folders?"), `radio_daily` ("Send me the radio digest every day", a
  draft automation), `reminders_list` ("Show my reminders"), `news_watches` ("Show what I follow"). A new topic, local checks, is shared
  by `host_check` and `agent_secrets_check` only, so each offers the other and the secrets check never follows the network audit; the
  audit's findings are offered after the radio digest. A file chat's chip never carries a file or folder name (an agent can write one).
  A run whose only step is its own tool (listing reminders or watches) still asks nothing.
- **2.98 (2026-12-02, v0.154.0)** — **Each next-steps answer is logged with why picks were dropped.** Live check of 2.97 on vertex
  (conv_20261202080319): "Check this computer for changes" got one chip, and nothing showed whether the model picked one or picked more
  that the checks dropped. `nextsteps.Pick` now returns `Picked` (the action ids shown, the number of picks, the kept steps, and each
  dropped pick's fixed reason: not JSON, not shown, not a fact, just ran, the owner's message, twice, over the limit, with its action id
  when it was one shown), and `offerNextSteps` logs one Info line "next steps picked" with them. No text or value the model wrote
  (an unknown action, address, port, check id) is logged. Nothing the owner sees changed.
- **2.97 (2026-12-02, v0.153.0)** — **Next steps stay on the topic of the chat, name only what the model read, and say they are coming.**
  Live check of 2.96 on vertex: a secrets check offered "What did the last audit find?"; the audit's "Explain" chip named a finding the
  model never read (the 7.4k-character result was cut in the middle by the agent's 3k cap) and its sentence did not say where the
  finding came from; and the chips came seconds after an answer that looked final. (1) *Topics.* Each capability tool has topics
  (`nextsteps.toolTopics`: network for `network_scan` and `audit_start`; network and this computer for `network_findings`; this computer
  for `host_check`; workspace files for `agent_secrets_check`), and each action has its own; an action is shown only when a tool that
  ran shares one. A run with no action left asks nothing (`nextsteps.Offerable`): a secrets check has no step today but itself.
  `prompts.NextStepsPrompt` adds: pick only an action that follows from the owner's question or the tools' findings; an unrelated step is
  worse than none. (2) *Facts the model read.* `network_findings` and `host_check` cut their lists, worst kept, to what fits the call's
  result cap (`proxy.FitCount`, the one `proxy.ResultCap` and `proxy.EncodedLen`, which replace the copies in `tools` and `scantool`) and
  count the rest; their facts are the listed findings only. Any tool whose text is still over the cap keeps no facts
  (`Agent.noteFacts`, logged "next steps: facts dropped"). (3) *Where it came from.* `nextsteps.Run.Add` marks each port and check with
  the tool that found it (`StepPort.From`, `StepCheck.From`), and an explain step says so: `Explain the finding "<title>" in my last
  network audit and what I can do about it.` (`in my scan`, `in the check of this computer`). (4) *The wait.* When steps are
  offerable the server publishes `next_steps` with `pending: true` first, and then always a second `next_steps` with the steps or none
  (`steps` may be null), after a failure, a cancel or the timeout too. The chat shows "Finding next steps…" under the answer (role
  status) until the second event, the next message, or 30 s (`useNextSteps.waiting`). Tests: `proxy/result_cap_test.go`,
  `findingstool_test.go` (`TestNetworkFindings_FitsTheResultCap`), `hostchecktool_test.go` (`TestHostCheck_FitsTheResultCap`),
  `assistant/next_steps_test.go` (`TestNoteFacts_ACutResultKeepsNoFacts`), `nextsteps/*_test.go`
  (`TestPick_OffersOnlyStepsOnTheTopicOfWhatRan`), `chat/conversation_service_test.go`, `useNextSteps.test.ts`,
  `NextSteps.component.test.ts`; visual `e2e/assistant-next-steps.visual.spec.ts` (the waiting line).
- **2.96 (2026-12-02, v0.152.0)** — **Next steps are picked by the model and written by code (ADR-0095); the fixed scan rules are gone.** A
  capability tool returns `models.FactsResult` (the text the model reads, plus `models.StepFacts`: devices by address with
  known/new/unlisted and a class from the closed table, open ports and finding ports, check ids with the program's own title, a chat
  scan's mode and canonical scope). `network_scan` (chat only, not an audit), `network_findings` and `host_check` return facts;
  `audit_start` and `agent_secrets_check` count as having run. The agent gives the model the text and, in an attended web chat, keeps
  the tools that ran and their facts (`Agent.StepsRun`). After the answer is saved and `session_completed` is published,
  `conversationService` asks the turn's model once (`nextsteps.Pick`; tool-free, thinking off on a local model, 2048 tokens at most, 20 s; system
  `prompts.NextStepsPrompt`) when one of `network_scan`, `network_findings`, `audit_start`, `host_check`, `agent_secrets_check` ran.
  The model is shown the owner's message, the tools that ran, the facts (at most 20 devices, 30 ports, 15 checks) and only the actions
  that fit (every tool they need was offered, their facts are there, a rerun of a tool that just ran is left out), never a tool's text.
  It answers `{"steps":[{"action","address","port","check"}]}`; a pick is kept only when the action was shown and every value is one of
  the facts shown, and the code writes the chip from the action's template (`core/nextsteps` action table). At most three, none twice,
  none that repeats the owner's message. `next_steps` (`NextStepsPayload`: steps, workspace; no `tool`) is published for the
  conversation after the run's end; a failed or unusable answer publishes nothing. The call runs inside the turn, which still holds its
  run-lane claim: Stop and the next message cancel it, and the turn is marked answered, so `/active-runs` (`Running`,
  `RunningConversation`, `RunningModel`, `Queued`) no longer reports it. A chat that ran no capability tool asks nothing more.
  `chat.Completer` is the one tool-free completion (the memory review and the timeline summary use it too). Tests:
  `nextsteps/*_test.go`, `scantool/facts_test.go`, `findingstool_test.go`, `hostchecktool_test.go`, `assistant/next_steps_test.go`,
  `chat/conversation_service_test.go` (`TestConversationService_ACapabilityChatIsFollowedByNextSteps`), `chat/completer_test.go`,
  `chat/service_test.go`; visual `e2e/assistant-next-steps.visual.spec.ts` (steps after `session_completed`).
- **2.95 (2026-12-01)** — **Next steps under the answer; the new-chat home fits a laptop; unknown commands refused.** (1) *Next
  steps (mock A).* Any tool may return `models.StepsResult` (the text the model reads, plus `models.NextStep`s: a label and the sentence a
  tap puts in the message box). The loop gives the model the text only and, in an attended web chat, sends `next_steps`
  (`NextStepsPayload`: tool, steps, workspace); an automation, a connector chat and another channel get nothing. The chat shows at
  most three chips under the last answer once the run is over (the latest tool's first), keyed by conversation, gone on the next
  message; a replayed event is shown once. Nothing is sent until the owner presses Enter. The first tool is `network_scan` in a chat
  (not an audit, not unattended): after a discover or ports scan, "Look closer at <address>" for the first device that is new or not
  on the device list, and "Scan every device for services"; after a services or checks scan, "Explain <address> port <n>" for the
  first check finding; after any, "Run this scan every night" (the assistant then drafts it with `draft_setup`). Only addresses,
  port numbers and the mode go in, never device text or names; a target that is not an address or a block leaves out the steps that
  repeat it. (2) *Device word.* A scan with the inventory read marks an address the inventory does not hold `"device": "unlisted"`
  (the header says what it means), so the model no longer guesses "new". (3) *Fence notes.* `prompts.FenceData` takes the source:
  file, radio and this-computer checks no longer end with "data reported by devices on the network". (4) *Home fit.* The roomy
  capability home has no padding of its own, the summary beside each area's title and 24 px lines; it fits 1440×900, 1366×768 and
  1280×720 without scrolling. (5) *Unknown command.* `POST /admin/api/commands/run` refuses a command-shaped word that does not exist
  ("/new"): "There is no /new command…", the text kept in the box; a path ("/etc/hosts") still goes to the assistant. Connector
  chats are unchanged.
- **2.94 (2026-12-01)** — **Stop the running model where it is shown; a waiting chat is listed (v0.151.0).** (1) The header's
  System stats panel (Running model section) and the Dashboard's Host health card (LLM and host) carry a **Stop** button
  for the loaded local model (`StopRunningModelButton`, the same `POST /admin/api/stop` as the Models page). It asks first,
  naming the model, because a stop ends a chat or automation using it. (2) A chat message is saved before the turn waits
  for the run lane or a loading model (`ConversationService.Hold`), so the conversation is in the list while it waits; a
  Stop during the wait marks the message stopped (as a Stop mid-run does) and is not reported as a failure, and a turn
  that could not get its model keeps the error under the message (`Drop`). (3) `network_scan` lists, per device the
  inventory holds, `"device": "known"` (the owner approved it) or `"new"`, and `"kind"` from the closed device-kind
  table (`netaudit.DeviceFact`); the owner's names and makers are never given to the model. (4) A port rule that knows its
  service by name (Telnet, Docker, a proxy, X11, rsync) stays quiet when the scan identified a different service on that
  port (Dropbear SSH on 23 is not "Telnet open"); a name from the port table or no name still fires on the number.
- **2.93 (2026-12-01)** — **Automations grouped by need; the assistant can start an audit.** The Automations list draws four groups in this order and hides an empty one: *Needs you* (the last run worked with warnings), *Failing* (the last run failed), *Running* (running or queued), *Quiet* (everything else). Quiet is folded behind a count while any other group shows, and open when it is the only one or when Select is on; the rows, columns, Run and Select behave as before. `audit_start` (netaudit category, LAN-gated, not read-only) runs one of the run's own workspace's audits through the same manual trigger as the Run button; it is offered in attended chat only (not an unattended run, not a connector chat), takes no target, and a name that is not one of that workspace's audits is refused. Two reviewed nmap scripts join the checks list (`sslv2`, `ssl-heartbleed`).
- **2.92 (2026-12-01)** — **The panel follows the agent profile; the draft check follows the guardrails (Feature Builder A7/A6 leftovers).** `GET /admin/api/capabilities` takes an optional `profile` (an id; an unknown one is the default, a malformed one is a 400): the chat's tools are resolved with that profile's `ExcludedTools()`, and the assistant screen sends the profile the conversation runs with and reads the panel again when it changes. `draft_setup` is checked against `unattendedOffers`: the registry's offers under an unattended context with the workspace's guardrails applied, so a tool a guardrail switches off is refused with where the switch is instead of saving an automation whose every run fails. Tests: `draft_offers_test.go`, `capability_handlers_test.go`, `useCapabilityPanel.test.ts`.
- **2.91 (2026-12-01)** — **Scan types the assistant may use (Feature Builder A3, second slice).** `GET/PUT /admin/api/netaudit/profiles` list the four ordinary scan profiles and switch one on or off (`Scope.SetProfile`, stored in `profiles_off`). Turning one **on** needs the passphrase, decided from the request's own content (a profile already on, or being turned off, asks for nothing), so it is not in the middleware's static step-up table; an unknown name is a 400; only this handler may call `SetProfile` (`TestOnlyTheProfilesHandlerSwitchesProfiles`). Network, Settings, Scanning gets a card, **Scan types the assistant may use**: a switch per type, what it is for, and in Advanced what it sends; a closed passphrase dialog leaves the switch as it was and says nothing changed. Tests: `scope_test.go`, `netaudit_profile_handlers_test.go`, `scanProfilesCard.component.test.ts`, `e2e/netaudit-scanprofiles.visual.spec.ts`.
- **2.90 (2026-12-01)** — **The draft card: the assistant proposes a setup, only the owner saves it (Feature Builder A6, first slice).** (1) The tool `draft_setup` (system category, read-only effect, hidden in an unattended run and a connector chat, dropped on a small window because its schema alone puts an 8192-token first request over its limit) takes a name, a task, a schedule, the tools and optionally the owner's own event wording. `capabilities.NewDraft` checks it against what an **unattended** run is offered (`Offers` under `WithUnattendedRun`, so chat-only tools such as `host_check` and the reminders are refused with their fix), against the create route's own name rule (letters, digits, `-`, `_`, at most 64; a test keeps the two in step) and against the scheduler's own trigger check; only cron, interval and manual exist, and an event wording is kept as a note ("runs on a schedule, not when ..."). A refused draft is a **plain error** the model corrects (never `ErrToolUnavailable`, which would stop the loop calling the tool). (2) On success the tool returns `models.DraftResult`: the loop sends `draft_ready` (`DraftReadyPayload`) to an attended web chat only and gives the model the text, which says nothing exists until the owner creates it. (3) `DraftCard` shows the name, when (the page's own `describeSchedule`), the task and the tools as text, the notes, **Save automation** and **Not now**. Save checks the name is free (no file is written for a taken name), writes `<name>.md` through the page's writer (which asks before replacing a file), then creates the automation through the existing route with `allowed_tools` set to the named tools, so "May use" is true; it needs no passphrase because it widens nothing. After saving: **Run it now**, **Open in Automations**. Live-only, like the other setup cards. (4) **Request log:** a refused draft is counted per workspace by kind and tool name (`draft-refusals.json`, at most 200 rows, never a word of the request), carried in the capability panel as `asked` (the five most refused, in plain words) and shown folded at the foot of the sheet, only when there is something. Not built: "Change it" (the editor cannot take a pre-filled draft), reminder and watch drafts. Tests: `capabilities/draft_test.go`, `toolregistry/capabilities_test.go`, `assistant/setup_needed_test.go`, `handlers/draft_name_test.go`, `persistence/draftrefusals_test.go`; `useDraftCards.test.ts`, `DraftCard.component.test.ts`, `e2e/assistant-draft-card.visual.spec.ts`.
- **2.89 (2026-11-30)** — **One clean message box, the model a run is on, and the folders the model can name.** (1) *Composer.* One rounded box with a steady border: the running glow (`ArcOrbitLoader`) is deleted. On a phone the + and the actions are round, drawn 32px with a 44px touch area (`.composer-circle::after`), the placeholders are "Message" and "Queue a message". One action at a time: send (muted until something is written, filled after); while a run goes, **stop alone** on a neutral surface (not red) and, once something is written, **queue** beside it. The "Thinking" row is one word that breathes (opacity only), no dots. (2) *Model.* `GET /admin/api/workspaces/{ws}/active-runs` adds `assistant_model` (the model the running turn was asked to run; the primary when it named none; absent when idle). The working chip reads "Working · <model>"; when the picker names another the box says "<model> applies from your next message", and a changed picker never stops a run. A queued message keeps the model the picker showed when it was written (`QueuedMessage.model`). (3) *Granted folders.* The `capabilities` tool also lists the workspace's granted folders (path and read only / read and change, at most 10, none for a connector chat) and the file tools' path text points to it; when a setup card was shown, the refusal the model reads adds that the owner has a button to press and must repeat the request. Tests: `useMessageQueue.test.ts`, `ChatInput.component.test.ts`, `AssistantChat.component.test.ts`, `capabilities_test.go`, `setup_needed_test.go`; visual `e2e/assistant-composer.visual.spec.ts`.
- **2.88 (2026-11-30)** — **The capability panel is usable, not a list to read (Feature Builder A7).** (1) Each ready panel line carries `try`, a fixed sentence from code (`panelTable`), never model text: "Look for secrets in agent files", "Scan my network for devices", and open ones that end in a space ("Remind me in 10 minutes to "). (2) In the sheet and on the roomy home a ready line is a button that puts its sentence in the message box (after a draft already typed, on a new line), closes the sheet and focuses the box; nothing is sent. A line waiting on the owner links to its fix; the tool id is no longer shown. The "See what each line needs" button is gone from the roomy home (its subtitle says what to tap); the phone keeps its one button. (3) `/can` takes no words after it: it is refused with "Type just /can" instead of ignoring them; a connector's list adds `Say: "…"` after a ready line. Tests: `panel_test.go`, `can_test.go`, `CapabilitySheet.component.test.ts`.
- **2.87 (2026-11-30)** — **The setup card for a granted folder (Feature Builder A7, third slice).** (1) A file tool refused a path outside the workspace and the granted folders (or a write in a folder granted for reading) is wrapped by `tools.offerFolder` in a typed `models.SetupNeeded{Kind: folder, Targets: [folder], Mode}`; the refusal text is unchanged, so it stays a security boundary. The folder is the nearest folder that exists on disk above the path (links resolved), never the model's spelling, and only one `GrantRules.CheckGrant` accepts: no card for home, its parents, key places or the service's data. (2) The guardrail denial calls `noteSetupNeeded`, so the same attended-web-chat-only, once-per-run rule applies; the `setup_needed` payload gains `mode` (read or write), and read and write of one folder are two cards. (3) `FolderSetupCard` shows the exact folder, what the assistant may do, **Allow folder · passphrase** and **Not now**; it previews through `POST /admin/api/grants/preview` (states: offered, refused with the reason, added when already allowed, error) and saves through the existing step-up route `PUT /admin/api/grants` with the list read again just now. **Try that again** fills the message box. Live-only, like the scan card. Tests: `folder_offer_test.go`, `setup_needed_test.go`; `useFolderSetup.test.ts`, `FolderSetupCard.component.test.ts`, `useSetupCards.test.ts`.
- **2.86 (2026-11-30)** — **The setup card: a refused scan offers the grant, in the chat (plan `assistant-ui/feature-builder-assistant-screen.md`; Feature Builder A7, second slice).** (1) When `network_scan` is refused for a block outside the declared ranges (or with none declared), the agent emits a live `setup_needed` event (`kind`, `target`, `workspace_id`; built from the tool's typed refusal, never the model's words) in an attended web chat only: not an unattended run, not a connector chat, once per block per run. (2) The chat shows a `SetupCard` above the message box for the conversation on screen: the block, the ranges now, how many addresses it covers (a warning above one scan's 1,024), what it sends, **Add range · passphrase**, **Open scan settings**, **Not now**. It asks the server what adding the block would do (`POST /admin/api/netaudit/scope/preview`) and decides its state from the answer: *offered*, *refused* (the reason, no Add button), *added* (already held, as a replay), *scanning off* (nothing named: a link, no call), *error* (Try again). **Add** reads the ranges again, saves them plus the block (`PUT /admin/api/netaudit/scope`, which now asks for the passphrase when it widens: the app's one confirm dialog; cancelling leaves the card offered with "Nothing was added"). Then **Scan <block> again** fills the message box; nothing is sent for the owner, since the refused tool is off for the rest of that run. **Not now** hides the card for the session, a replayed event included. (3) A card is live-only, like the approval prompt: it is not stored, and an event that arrives before its conversation is open is dropped with the other early events. Tests: `scope_plan_test.go`, `netaudit_scope_stepup_test.go`, `netaudit_scope_preview_test.go`, `scantool_test.go`, `setup_needed_test.go`, `no_tool_widens_test.go`; `useSetupCards.test.ts`, `useScanRangeSetup.test.ts`, `SetupCard.component.test.ts`; visual `e2e/assistant-setup-card.visual.spec.ts`.
- **2.85 (2026-11-30)** — **The new chat shows what the assistant can do; a phone shows one button (plan `assistant-ui/feature-builder-assistant-screen.md`; Feature Builder A7, first slice; replaces the three starter prompts of 2.78).** (1) *Capability panel.* `GET /admin/api/capabilities?workspace=<id>` returns four areas (Files, Network, This computer, Reminders), each with `summary` and `items` (`label`, `tool`, `status` ready | needs_you | off, `detail`, `fix`, `fix_to` workspace_grants | scan_ranges | scan_profiles | guardrails) and the counts. Availability is what the chat is shown for that workspace (the registry's gates, then the guardrails), so a line is never ready for a tool the model cannot use; it reflects the General agent (a selected agent profile may hide more). It only reads; only the owner's own step, with the passphrase, widens anything. (2) *Empty chat.* A roomy screen: the capability home, cards by area, each line a dot with its state in words for a screen reader. A phone (`compact`): a heading, one line and one button, "What can I do here? n ready", bottom-aligned by the message box; nothing is listed until asked. (3) *The sheet* (`CapabilitySheet`, teleported to body): opens from that button, the + menu ("What I can do here"), the tools row ("What I can do", roomy screens) or `/can`; a bottom sheet on a phone (width capped on a wide screen), a panel on the right on a roomy one; the four areas as folded details, the first that has a *needs you* line open; a line that waits on the owner has its fix and a link to where it is made (`utils/capabilities.ts`). (4) `/can` is a backend command (`core/commands/can.go`): the web composer opens the sheet instead; a connector gets the panel as text without the workspace, scan ranges and folders. (5) *Phone composer.* The + and the send / stop / expand buttons sit inside the message box's border (one grid cell, the box's padding leaves their room, `--btn-count`); a send that cannot send has no brand offset. (6) *External access.* The tag on the workspace list and header follows a granted-folder change at once (`useExternalAccess`, written by `useWorkspaceGrants`). Tests: `panel_test.go`, `can_test.go`, `capability_handlers_test.go`, `useExternalAccess.test.ts`, `useCapabilityPanel.test.ts`, `CapabilitySheet.component.test.ts`, `ChatInput.component.test.ts`; visual `e2e/assistant-capabilities.visual.spec.ts`.
- **2.84 (2026-11-29)** — **One look for the second level of navigation.** The sub-tabs under a dashboard tab (Network's five, the Newsroom's Brief and Feed) and the groups of Network → Settings were outlined pills with a brand-coloured ring on the open one, so under the tab's brand underline a row showed two strong marks, and a third came from the Feed/Left-out switch on the same page. They now share one `.sub-tab` class (`src/style.css`): plain words, the open one softly filled (`bg-surface-active`), no frame and no brand colour, the same look as `SegmentedControl` `variant="compact"`; 44 px high on a phone. The unread dot on a sub-tab stays brand: it is the only brand mark on the row. Level one (`dash-tab`, `stack-tab`, SegmentedControl `tabs`) is unchanged. The brief's watch chips (`NewsroomWatchChips`) are a filter, not navigation, and keep their outlined look.
- **2.83 (2026-11-29)** — **Simple or Advanced only where something changes with it.** The switch used to show on any dashboard board that held a Network or Radio card, so the Newsroom's Brief and Feed wore it (a layout saved before ADR-0089 still listed network cards on them) with nothing to switch, and its row took a line of a phone's screen. Now (1) a board that shows a view shares nothing (`stackSourcesOf`), and `reconcile` empties a view board's cards; (2) a card whose content reads the mode is marked `detail: true` in `cardRegistry.ts` and the switch shows only on a board holding one (`boardHasDetail`): Network Devices, Findings, Audits, Activity and Traffic, and Radio Around you, My devices, Your Wi-Fi networks and Findings; Network Overview and Radio Radios on this computer and Claim and manage devices have none; (3) Help stays with Network (`NetauditToolbar` takes `detail`); (4) the sub-tab row's trailing slot is hidden while empty. The readiness banner above Network boards still reads the mode (plain or technical wording) but is not counted: it shows only while something is missing.
- **2.82 (2026-11-28)** — **Settings → Connectors → Weather (ADR-0092).** A third Connectors section next to Communication and Search: a **Forecast service** list (Open-Meteo, WeatherAPI.com, Met Office · UK only; the list, region and key rule come from `config.weather_providers`), the service's **Key** (`StoredKeyField`: bullets and the last four once saved, replace and remove, saved before the settings, never read back), one **Place** picked from a search (what is typed goes to Open-Meteo's place search whichever service is chosen, said beside the field; a place is only ever picked, never typed as coordinates; stored rounded to 0.1°), a "Not set up / needs a key / Set up" line, and **Test**, which reads what is saved, fresh, and shows the next six hours (condition word, °C, chance of rain, km/h; a value the service did not give is a dash) with the attribution, or the problem with what to do (`WEATHER_PROBLEM_FIX`). Test is disabled while anything is unsaved. API: the weather block rides `PUT /admin/api/system` and `GET /admin/api/state` (`weather`, `weather_providers`); `GET /admin/api/weather/search?q=`; `POST /admin/api/weather/test` (200 with `ok`, `state` and `problem` either way); the key is the tool secret `weather:<service>`. Tests: `WeatherSettings.component.test.ts`, `e2e/settings-weather.visual.spec.ts`.
- **2.81 (2026-11-28)** — **Storage in groups, Stacks in Settings, and explanations behind an (i) (branch `storage-redesign-quiet-ui`).** (1) *Storage* (Settings · Storage & logging · What is stored): groups — **This service**, one per stack that keeps files (menu order), **Your workspaces**, then **Other files (n)**, a folded, muted group for what nothing describes (still listed, never alarming); largest first, each group with its total, one line a row (name, cap and records for a stack file, size); where a store is removed is behind the row's (i), not a line of its own. The server describes more names (`dashboard.json`; the old playbook folder, `topics.json`, `netaudit-web-templates` and `.setup-paths` as "Old files no version reads now"), folds a database's `-wal`/`-shm`/`-journal` into its row (`datausage.kindOf`), and shows the workspaces folder once (`withoutWorkspaces`), still counted in the total. A stack file's title is its file name; its group names the stack. The Newsroom file keeps its two clear buttons, side by side, asking once. (2) *Stacks.* The **Add a stack** menu entry, the `/stacks` page and the `stacks` destination are gone; **Settings → Stacks** (`StacksSettings.vue`) lists every stack with whether anything of it is on and links to its Modules page, so a stack switched fully off can still be switched back on. (3) *One way to explain.* `InfoTip` (replaces the unused `InfoTooltip`): an (i) that opens on a mouse hover, a tap or Enter/Space, closes on Escape or a press elsewhere, is tied to its button with `aria-describedby`, and opens as a card at the bottom of a phone. `Panel` and `PageHeader` take `info` (an (i) beside the title, on a phone too). Rule: an explanation of *how something works* goes behind an (i); a problem, an empty state's next step and the question before a destructive action stay in the page. Applied to Storage, Stacks and the Settings head; the pages with the most always-visible text are listed in the handoff. Tests: `InfoTip.component.test.ts`, `StorageReportCard.component.test.ts`, `StacksSettings.component.test.ts`, `groups.test.ts`, `datausage_test.go`; visual `e2e/settings-storage.visual.spec.ts`.
- **2.80 (2026-11-27)** — **System stats shows what the service itself costs (branch `system-footprint-and-visual-fix`).** A **This service** section in the panel lists the llm-proxy process and, while a local model runs, its model server: CPU (a share of one core, like `top`; "Measuring…" until the second read), resident memory with its share of RAM, GPU memory (dedicated, plus the shared part where the driver reports it, "Not reported" otherwise), threads, open files (Linux only) and uptime; and one line of the service's own Go runtime (heap of total, goroutines, GC cycles). New `GET /admin/api/metrics/footprint` (`metrics.FootprintReader`, `platform/metrics/footprint.go`). The section is folded behind **This service · Show details** (the choice is kept while the page stays open), and it is read **only while the panel is open and the section is expanded** (`useFootprint`: one read on expanding, then every 5 s, paused on a hidden tab, stopped on folding or closing), never by the strip's 10 s poll; the panel itself never reads it; the server caches for 2 s. Only two pids are read, the service's and the active model server's (no process-table walk); CPU is the delta of cumulative CPU time between reads, keyed by pid and start time so a reused pid starts a new baseline. Linux reads procfs and, for GPU memory, DRM fdinfo (`drm-memory-vram`, `drm-memory-gtt`; amdgpu only, Intel names its memory lines differently and is not read) and then `nvidia-smi --query-compute-apps` when installed; macOS reads libproc through gopsutil (a build without cgo makes gopsutil run `ps` per figure, still only while the panel is open) and reports no per-process GPU memory or open files. Also: the four `models.visual` baselines were regenerated (the page scrollbar's stable gutter, 11 px in this Chrome, narrows the page; the old baselines had none).
- **2.79 (2026-11-26)** — **Models: providers, keys and models in one view (v0.146.0; ADR-0091, plan `ARCHIVE/cross-cutting/models-providers-options.md`; amends 2.77).** (1) *Tabs and addresses:* Models · Engine · Routing; the Models tab is `ProviderRail` beside a pane, at `/models`, `/models/providers` and `/models/providers/:provider` (`toModelsProvider`, `MODELS_PROVIDERS_SEGMENT`; one route name, so the leave guard ignores a provider switch). The rail lists All models, This computer and each cloud provider by name with its summary (`domain/models.ts` `railEntries`, `providerSummary`). (2) *Panes:* All models is the catalogue of 2.77; This computer shows the local models (`ModelsCatalog` with `hideScope`) and the files found on disk (`ModelDiscoveredFiles`, moved from Engine) with a link to Engine; a provider (`ProviderPane`) shows its keys (`ApiKeySettings`) and its models grouped under the key that serves each (`groupModelsByKey`), Add a model in the header and per key, Edit, Gemini's Vertex AI fields, and a ⋯ menu (`ProviderMenu`) with Remove all models and Remove all keys, each confirmed. (3) *Keys:* `ApiKeySettings` keeps the Add key form closed until Add key is pressed; its Base URL placeholder is the provider manifest's `default_base_url` and empty when there is none (it was the literal OpenAI URL for every provider); it no longer holds Remove all keys. (4) *Phone:* All models opens with a Providers row; `/models/providers` is the rail as a screen of its own; a provider has a back link to it. (5) Old `/settings/<provider>` redirects go to `/models/providers/<provider>`. Constitution III.8 is unchanged.
- **2.78 (2026-11-26)** — **A calmer assistant and one layout for every automation (v0.145.0; plan `assistant-ui/assistant-calm-mobile.md`, review `audits/2026-11-26-assistant-automations-service-review.md`).** (1) *Assistant.* A chat opens at its latest message (`ChatMessages.settleAtBottom`: pinned to the bottom while lazily drawn turns lay out, until the reader scrolls; pitfall 80). A failed turn's activity line reads "Failed after 1s" and the turn shows a sentence, a hint and **Try again** / **Open Models**, with the stored error behind **Details** (`describeRunFailure`, `utils/assistant/runFailure.ts`). A finished turn's activity line names what it did ("Searched the web, read a web page · 48s"; `summarizeSteps`). A thought in the step list is one line until opened. The model / tokens footer shows on hover or focus where there is a pointer and under the latest answer on a touch screen. "Remembered: …" replaces the memory-saved label. Send is an up arrow. The chat uses the width of the page (no 52rem reading column). A new chat shows three starter prompts that fill the message box. (2) *Phone.* On the Assistant page the top strip is not drawn: the chat's bar holds the conversations button, New, the chat title over its workspace and Run settings; the message box is one row whose **+** opens Commands and Review memory; the tab bar is hidden while the message box has focus (`useComposerFocus`). Each chat in the list has one ⋯ that opens Pin, Rename, Stop and Delete under it, and the list's head is the workspace switcher (the phone's Assistant page has no top strip; "phone" is below `sm` for both the shell and the chat). The header's token rate is hidden on a phone while it reads 0. (3) *Automations.* The list has a **Last run** column ("worked 14 hours ago in 4m 7s", "failed …", "running now", "not run yet"; `lastRunSummary`) and, on a phone, one row per automation with Run (`DataTable`'s optional `mobile-row` slot; without it a table keeps the stacked card). Every automation's page has the tabs Results · Live run · History · Setup (as the network audit's page already had); Results shows the last output without the runner's preamble (`reportBody`), or "Running now" with **Watch it live** while a run is on, History holds saved reports, the journal and runs (one line per run on a phone, no id column, **Clear runs** as a quiet button), Setup the configuration.
- **2.77 (2026-11-26)** — **Models is one page for everything about models; Settings holds none of it (v0.142.0; ADR-0090, Constitution III.8 amended).** (1) *The Models page* (`/models/:tab?`, `toModels(tab?)`): **Models** (the page without a tab) shows every model, local and cloud, as cards or a list (`ModelsCatalog`; the choice is kept with `usePersistedState` key `models-view`; a phone always shows cards), the running model first, then local, then cloud (`domain/models.ts` `orderModels`), with a filter and All / Local / Cloud; a card names its state, routing role (Primary / Fallback), what it is and, for the running model, how long it has run and its last call; Start / Stop (one local model at a time) and Edit. **Providers** is one folding section per cloud provider (`ModelProviders`: keys through `ApiKeySettings`, Add a model, Gemini's Vertex AI fields, Remove all of its models). **Engine** is the local engine (`ModelEngineSettings`: model directory, llama-server, host IP, default arguments, environment, idle timeout, GPU reading), the files in the model directory that are not added yet (`ModelDiscoveredFiles`) and the model processes (`InfrastructurePanel`). **Routing** is primary, fallback and helper model, run lanes, chat priority, tool result size and external requests (`ModelRoutingSettings`). Engine, Routing and the Vertex AI fields edit the shared configuration draft with one Save row and one leave guard. (2) *The editor* is a side panel (`ModelEditorPanel` over `ContextDrawer`, teleported to the body; a full-screen sheet on a phone) opened on a model, a new model of a provider (it asks where the model runs first) or a file found on disk (`ModelEditorOpen`); `ModelEditorForm` is the former add / edit form with Basics, then `ModelTuningFields` in three groups: Limits (a local model's output cap, thinking budget and history as one sentence "set by the server", never inputs; editable for a cloud model, with no step or max), The agent, and tool format, time limits and safety timeouts folded with a count of what is set ("all default"). An unset select shows its default option. Closing with unsaved edits asks first. (3) *Reading* stays on Dashboard › LLM and host: the Host health card adds how long the running model has run and its last call, and at the large size today's calls by model (calls, failures, a local speed or a cloud model's tokens, from the model stats of ADR-0085). The header's System stats panel opens with a **Running model** section (name, port, ready or loading, uptime, last call; "No local model running"), read from `/state` when it opens. (4) *Settings* has four tabs: General (Agents, Memory & reminders, Storage & logging), Safety, Connectors and Appearance; `/settings/local-models`, `/settings/local`, `/settings/processes`, `/settings/runs` and every provider section redirect to the Models tab that holds them.
- **2.76 (2026-11-25)** — **Page boards, and a stack's page is for setting it up (v0.141.0; ADR-0089).** (1) A shipped board template may carry a `view` (`newsroom-brief`, `newsroom-feed`; `viewOf` in `domain/dashboard.ts`, components in `components/dashboard/boardViews.ts`): the board draws that one component in place of the grid, full width or at the usual page width (`wide`), and editing it shows no Layout, Add card or Reset board (`DashboardToolbar` `cards`). (2) The Newsroom is one dashboard tab (group `newsroom`) with sub-tabs **Brief** (`newsroom`) and **Feed** (`newsroom-feed`); the saved `newsroom` board's old cards are not drawn. (3) Dots: Brief while a brief waits unread, Feed while alerts do, the Newsroom tab while either does; in the menu the dot is on **Dashboard**, no longer on Newsroom. (4) The dashboard's head, tabs, edit bar and notices do not print. (5) Every stack's menu entry opens its stack page; `docs/architecture/checklists.md` → Adding a stack.
- **2.75 (2026-11-25)** — **One page head on a phone, and the dashboard edits behind one button (v0.140.0; plan `ARCHIVE/cross-cutting/compact-page-head.md`).** (1) *Page head.* `PageHeader` leaves the eyebrow and the subtitle out below `sm` on every page (the `subtitleHiddenOnPhone` prop is gone) and the title is `--text-title` (24 px; `--text-display` from `sm`); the title and the page's actions share a row and the actions wrap under it when they do not fit. `phoneContext` keeps both for a page whose eyebrow and subtitle carry its own facts (one automation: its workspace and trigger). (2) *Tabs.* Stack tabs and dashboard board tabs stay 44 px tall with tighter side padding on a phone, and the board tabs get the whole width. (3) *Dashboard.* Reading shows only **Edit** (a quiet text button with a pencil) in the page head; it reads **Done** while editing. Editing opens a marked bar under the tabs, "Editing <board>", with Layout (from `sm` only: a phone shows every card full width), Add card, **Add board** (moved from the tab strip, with Put every board back as shipped) and Reset board; renaming and removing a board stay under the tabs. Measured on a 390 × 844 phone: the first card starts under 130 px below the title (`e2e/dashboard.visual.spec.ts`).
- **2.74 (2026-11-19)** — **Network is one dashboard tab with five sub-tabs; Settings → Watching is two groups; the page scrollbar keeps its room (v0.113.0; ADR-0070).** (1) *Sub-tabs.* A stack that ships several boards is one tab in the strip with a row of sub-tabs under it (`DashboardBoardTemplate.group`, `boardTabs` in `domain/dashboard.ts`; the stored layout is unchanged). Every shipped board of the group is a sub-tab, present on the saved layout or not; opening a missing one adds it, if its stack is on. A shipped sub-board is not renamed or removed alone. Simple/Advanced and Help sit at the end of the sub-tab row. (2) *Network boards:* Overview (`network`), Devices, Traffic, Findings, Activity. (3) *Cards.* New `network-overview` replaces `network-posture`, `-changes`, `-figures`, `-standing` and `-coverage`; the **Devices** card switches to *Nearby, not on your list* (retires `network-nearby`); **Traffic** carries the route trace (retires `network-trace`); **Findings** switches to *Ways in* when an audit has run with the module on (retires `network-attack-paths`). `toNetworkCard` opens the sub-tab that holds a card (`NETWORK_CARD_BOARD`). (4) *Settings groups* are `scanning`, `devices` (Devices & Wi-Fi), `router`, `outside`, `data`, `helper`; `?group=watching` is gone. (5) *Limits:* `MAX_BOARDS` is 20 (frontend and `core/dashboard`). (6) `html { scrollbar-gutter: stable }` and the same on a card's scrolling list: on a tall screen the dashboard's height sat near the window's, the page scrollbar appearing narrowed the cards, their text re-wrapped, the page shortened and the scrollbar left, again and again (a constant flicker).
- **2.73 (2026-11-19)** — **Reminders is a stack page (v0.112.0; ADR-0068).** The menu entry moves into the Stacks group (shown only while the Reminders module is on, as Network, Agents and Radio are); `/reminders` has two tabs, **Reminders** (the list and its forms, unchanged) and **Modules** (`/reminders/modules`, the one switch), and the Stacks page links to it. The Reminders card and the stack follow the stack's state like any other (ADR-0066). A saved dashboard layout that predates a shipped board gets it when a stack page links to it (the link used to do nothing). The Radio Sensors and Agents record changes of 2.72 ship in the same release.
- **2.72 (2026-11-19)** — **Radio Sensors and the Agents record are cards (v0.111.0; ADR-0066 amended).** The Radio page has Listening and Modules; the radios on this computer are the card `radio-sensors` ("Radios on this computer", on the shipped Radio board), and `/radio/sensors` opens it. The Agents page has Lock down and Modules and links to a new shipped **Agents** board holding the `agents-activity` card, which at its large size also lists where automations fetch from (what the page's Activity tab showed). Same data and routes; no backend change.
- **2.71 (2026-11-19)** — **A stack can be switched all on as well as all off (ADR-0067, amended).** `POST /admin/api/stacks/{stack}/on` switches on every module that is off, in dependency order (a module that needs another waits for it), and answers like `/off`; 403 `reauth_required` only when a module that would change needs the passphrase, checked before anything changes. The Modules tab shows **Switch stack on** and **Switch stack off** side by side (a stack is on while any module is, so each says it switches all its modules), each confirmed, each disabled when nothing would change. The passphrase is asked per module's `step_up` flag, so a stack whose modules are not guarded (Radio sensors send nothing) switches without it and Network's guarded ones ask: that is the rule, not an inconsistency. A card whose size used to cut its list (Recent conversations, Agent activity, What changed, Recent runs, Network posture) now lists everything it has (up to 50; the Recent runs table still shows the latest five) in a list that scrolls inside the card (`CARD_LIST_SCROLL`: 18 rem on a small card, 36 rem on a large one), so a smaller card shows fewer rows at a time and never hides the rest.
- **2.70 (2026-11-19)** — **A stack can be switched off, and Home ships minimal (v0.109.0; ADR-0067).** (1) A stack has no setting of its own: it is on while a module of it is on (the menu, board and cards already read that). `POST /admin/api/stacks/{stack}/off` switches off every module of it that is on and answers with the stack as `PUT .../modules/{id}` does (404 unknown stack; 403 `reauth_required` only when a module that is on needs the passphrase, checked before anything changes; 500 naming the module a write failed on, the ones before it stay off). The stack's Modules tab shows **Switch this stack off** (confirmed through `ConfirmDialog`) while any module is on, and a line saying the stack is off when none is; no route switches a stack on. (2) The shipped **Home** board holds one card, **Recent conversations**, which no stack board shows; anything more is the person's choice (Add card or Pin to Home). A saved Home is unchanged.
- **2.69 (2026-11-19)** — **The stack pages keep only control; the dashboard holds the rest (ADR-0066).** (1) The Network page has two tabs, Modules and Settings (the router setup is under Settings → Watching); Radio keeps Listening, Sensors and Modules; the old addresses `/network/devices`, `/findings`, `/traffic`, `/audits` and `/radio/devices` redirect to their card (`?board=&card=`, keeping `finding` and `device`). (2) New cards: Network **Devices** (now the full list with its decisions, replacing the read-only card), **Findings**, **Audits**, **Nearby**, **Trace a route**; **Traffic by device** carries the look; Radio **Claim and manage devices** and **Your Wi-Fi networks**. (3) One shared `useEnabledStacks`; the menu entry, board and cards of a stack with nothing on are hidden (saved layout kept); an **Add a stack** entry (`/stacks`) shows while one is off. (4) The menu's Network and Radio open their own page (Network → Modules, Radio → Listening) and are current on it; the board is reached by the page's "Open the board" link or the dashboard's board tabs, and while it is open the Dashboard entry is the current one (changed in v0.108.0). (5) A shipped board saved before a card existed offers it once (`newShippedCards`); the Add board menu has Put every board back as shipped, after a confirmation. (6) The grid packs by measured height on 4 px rows (supersedes 2.68 decision 2's "no gap filling"). Simple/Advanced, Help and the readiness banner sit above any board with a Network or Radio card.
- **2.68 (2026-11-19)** — **The dashboard's card controls work, and the remaining views are cards (v0.106.0; ADR-0065, plan `ARCHIVE/cross-cutting/control-center-dashboard.md`).** (1) *Controls.* A card's height is 1x (its content) or 2x (at least 28 rem), never a row span; cards flow in board order without gap filling, so earlier and later move one place on screen; focus stays on the Move button; only the grip drags; the arrange controls are covered by a real-layout browser test. (2) *Cards.* New: **What happened lately** (the Timeline; the Network page has no Timeline tab and `/network/timeline` falls to Devices), **Traffic by device** (the device list, headline, map and places; the Traffic tab keeps the look, the router setup, Trace a route and the tables line), **My devices** (Radio; read-only: the Radio page's My devices tab keeps Claim your devices, Add or remove a device and the networks), **Devices** (Network, read-only inventory with presence and what Radio heard), **Recent conversations** (assistant) and **Agent activity** (agents; read-only, the lock down switch stays on the Agents page). Added to the Network and Radio shipped boards: Timeline, Traffic, My devices; the others are in the catalogue only. A card made of several Panels provides `IN_DASHBOARD_CARD` false for its subtree. (3) *Only what is on.* `StacksService.list` (`GET /admin/api/stacks`, existing) tells which stacks have a module on; the catalogue and the Add board menu offer a stack's cards and board only then (unknown: everything). (4) *Polling.* `DashboardCardFrame` holds the one `IntersectionObserver` and provides `DASHBOARD_CARD_VISIBLE`; `usePolling` skips its tick while the card is out of view and runs once on return. (5) *Links.* `BOARD_HINT` names a board and optionally a card; `/dashboard?board=&card=` says when the saved board lacks the card and offers "Add it". (6) *What is watching* says when the modules could not be read. No backend change.
- **2.67 (2026-11-19)** — **The Dashboard: boards of cards, and the stack pages keep control (v0.105.0; ADR-0064, plan `ARCHIVE/cross-cutting/control-center-dashboard.md`).** (1) *Shell.* The app opens on **Dashboard** (`/dashboard`, route name `dashboard`; it replaces Overview, and `/` redirects to it whichever workspace was used last). It leads the navigation and the phone bar (Dashboard, Assistant, Workspace, Automations, More); **Reminders** moved under More on a phone. (2) *Model.* The Dashboard is the page, **boards** are its tabs and **cards** are the tiles. Home is fixed and mixes cards from every source; a stack ships its own board (LLM and host, Network, Radio, Automations) from the same cards; boards can be added (blank or shipped), renamed and removed (Home cannot be removed). A card is defined once (`components/dashboard/cardRegistry.ts`: source, title, default size, control page) and a board only places it. Sizes are S, M, M+, L and Full on a grid of twelve columns (3, 4, 6, 8, 12) and one or two rows; below the tablet width every card is one full-width block. A layout menu re-flows one board (Default, Compact tiles, Two columns, One column; it reads Custom after a card is moved or resized by hand); **Arrange** shows each card's width and height, move earlier and later (and drag), **Pin to Home** on a stack board, and remove; **Add card** lists the catalogue by source; **Reset board** restores a shipped board. (3) *Cards adapt.* The frame measures the card's own width and provides its size (small under 300 px, medium to 559 px, large from 560 px; on a phone, large): the card shows only the version that fits, so a board of six Network cards costs one read (`useNetworkSnapshot`: one overview, one timer, started with the first card and stopped with the last). A `Panel` inside a card draws only its content (the card is the panel). (4) *Persistence.* The layout belongs to the server, so it follows the owner to every browser: `GET`, `PUT` and `DELETE /admin/api/dashboard` (`{boards: [{id, name, cards: [{id, cols, rows}]}]}`; an empty list means the shipped boards; the core refuses more than 12 boards or 40 cards a board, an id that is not short lower-case words, a name over 40 characters and a width or height the grid does not offer; a factory reset forgets it; an ordinary signed-in request, not step-up). The board open in a browser is remembered in that browser, and `?board=` opens one. (5) *Stack pages.* The Network page no longer opens on an Overview: its tabs are Devices (the page without a tab), Findings, Traffic, Timeline, Audits, Modules and Settings, and the Overview's parts are cards (posture, what changed, figures, what is watching, ways in, standing). The Radio page loses **Around you**: the radar, what changed, the channels and the findings are cards, and **Find my device** and **Help it learn** are one section, **Claim your devices**, on My devices. A line under each stack's tabs links to its board. No card switches or changes anything: the arrow on a card opens the control page. Removed: `OverviewView`, `NetworkOverviewPanel`, `RadioAroundLink`. Not built: Timeline and Traffic cards, one device list for the four that remain (plan, "Left").
- **2.66 (2026-11-12)** — **Modules tabs say when a module last ran, what is wrong, and where to go when one is blocked (v0.83.0; plan `agents-stack-watch`).** `GET /admin/api/stacks/{stack}` adds three optional fields to each module: `last_run` (ISO time; absent before the first run and while the module is off), `problem` (the running stack's own fixed phrase, for example "the queue was full and some events were not recorded"; absent when nothing is wrong) and `blocked_by` (the ids of the modules it needs that are off). They are read from the hosted stack's status when a stack is described module by module, never for the summary counts. The status line of a module that is on adds "last ran 3 hours ago" and shows a problem in amber ("On · sends a message · last ran 3 hours ago"); a blocked module shows one "Go to <module>" pointer per module it needs that is off, which scrolls to that tile and focuses it. Today the Agents stack reports both parts and the Network stack the DNS check. A pointer to the Guardrails setting for the network-access blocks is not built: the readiness reason is text only.
- **2.65 (2026-11-12)** — **"New today" on the Traffic page, and a Router connections module (v0.77.0; ADR-0048, Constitution I.15 amended).** `RouterPlace.new` (true when the place's company or country was first seen for the device in the last day, after the device's first day of history) and `RouterConnState.watching` (the module is on) come from `GET/POST /admin/api/netaudit/router-connections[/read]`; nothing else about those routes changed. The page shows a "New today" figure, a filter (`New today N`), a chip on the company and on the place (`TrafficPlaceGroups`, `TrafficGroupPlaces`), and, on the router card, whether a history is being kept with a link to Modules (`TrafficRouterSetup`). The switch is the module **Router connections** on the Modules tab (step-up, off by default, ready only when the router's setup is finished). While on, each read is added to a bounded history on disk of companies and countries (`core/netaudit/routerhistory`; no addresses), the nightly report's own code reads the router once per run (`RunReporter.addRouterConn`), and findings `router_new_company` and `router_new_country` (low) are added for the devices the audit scanned; a failed read is said in the report's note and shown as stopped (`MonitorRouterConn`). No agent tool can reach any of it (`TestOnlyTheServiceCodeReachesTheRouter`).
- **2.64 (2026-11-12)** — **The Traffic tab is organised by device (v0.76.0; plan `network-traffic-by-device-redesign`, option D chosen by the owner).** One list of devices (`TrafficDeviceRail.vue`: a search, "Needs a look" first from the phone-home flags, the rest busiest first, in a list that scrolls; on a phone one button opens the same list) and the picked device's page (`TrafficDevicePane.vue`): who and where read, four figures, a map, and the places by company or country. This computer (from its look) and each device of the router's table are the same page, built from one model (`PlaceRow`, `utils/netaudit/places.ts`: `placesFromHost`, `placesFromRouter`, `groupPlaces`, `placeDots`, `trafficDevices`); only the measure differs (bytes for this computer, connections for the router, which keeps no bytes) and the page says so. The map no longer needs a look at this computer: a router device's places with a city are drawn, the view fits the dots and the route, a dot picks its company and a second press clears it, places with no city are counted and listed on request. A place's **Route** opens `TrafficRoute` under it (beside the list on a wide screen, under the company on a phone) and draws on the map; it says the route is traced from this computer. A device that only asked the router for names is a device of the page, with its names (`TrafficDeviceNames.vue`, replacing `TrafficLookups`). The router setup is `TrafficRouterSetup.vue` (the device list left it); `TrafficTab` provides one `useRouterConnections` (`ROUTER_CONN_INJECTION`). `TrafficReport` keeps the rest of this computer's look (this network, broadcast chatter, kinds, Advanced tables) under its page and no longer draws a map or lists the internet; the headline is `TrafficHeadline.vue`. `TrafficOtherDevices`, `TrafficRouterConn`, `TrafficLookups` and `mapDots` are removed; `MapDot.bytes` is now `weight`. No route or server change. Not built: a "New today" filter and per-device history of reads (need the owner's decision to store reads), a home marker (the program does not know where the network is).
- **2.63 (2026-11-11)** — **Broadcasts are chatter, never the internet; the map links to the tables.** The look on vertex filed 255.255.255.255 under "On the internet" (and asked for the city table to map it) and the network's own broadcast address, 192.168.50.255, under "On this network". The server now marks a conversation and a destination `shared` when the frame went to a broadcast or multicast IP address or hardware address (which catches a subnet's broadcast address), and never counts it as internet; `talkGroupOf` and `trafficPlace` check shared before internet, so a look kept before the mark reads right too. The map's "download the table" line links to Settings → Downloaded data (`TRAFFIC_MAP_OPEN_TABLES`).
- **2.62 (2026-11-11)** — **The Traffic tab answers plain questions: how much went where, where on the map, who it talked to, and the route to one place** (plan `network-traffic-view-redesign`; supersedes the layout of 2.61). (1) *Summary.* One sentence (`trafficSentence`: sent and received, or "could not tell which way it went" when `direction_unknown` is set or nothing counted as sent or received with bytes passing through, never "nothing was sent"), a second line (to the internet / on this network, the encrypted share, the lookups), this program's own page and API set apart (`self_bytes`, `selfLine`), and "only this computer's own traffic is seen". The four totals and the per-second chart are Advanced only. (2) *On the map* (`TrafficMap.vue`, ADR-0046): when a look has internet places, one dot per city of the city table (`mapDots`, joined by city, sized by traffic, the open place marked; a click opens it) on a land outline built into the page (`constants/worldLand.ts`), and for an open, traced place a line through its routers with a city (`routePoints`); without the city table, one line saying how to get it. (3) *Who it talked to* (`TrafficTalk.vue`, `talkGroups`): one row per place in three groups, **On the internet**, **On this network**, **Broadcast chatter** (a closed `<details>`); a row is the name (DNS or TLS name, the inventory's name, or the address), what it was (`serviceOf`: "HTTPS", "UDP 9999", "SSH to this computer :22" for a conversation served here), who runs it and where (`ownerLine`), a bar and ↑sent ↓received; this program's own conversations (`self`) are left out. (4) *A place opened* (`TrafficDetail.vue`): "Run by" the holder's own name (`ownerName` drops the "HANDLE - " prefix), "used in Toronto, Ontario, Canada (approximate) · registered in United States" said apart (`usedIn`, `place_country` against `country`), conversations by service, and for an internet place **Route from this computer** (`TrafficRoute.vue`, `useRouteTrace`; Constitution I.14, ADR-0045): a step-up "Trace the route", the steps (address, operator and city, best time, "2 of 3 answered", "no answer" for a silent step), and the outcome; polled every second while a trace runs; "needs Linux" when `supported` is false. (5) *Advanced:* the Operators / Countries bars (`TrafficWhereView` is now `operators | countries`) and the kinds and conversations table. (6) *Tables.* The two `DestinationDataCard`s moved to Settings → Downloaded data, retitled for what they do on Traffic; the Traffic tab keeps one line (`TrafficTablesLine.vue`) linking there. `TrafficPlaces.vue`, `placeGroups`, `kindsByAddress`, `destinationLabel` and their constants are removed. Routes: `GET /admin/api/netaudit/route-trace` (`{supported, traces}`), step-up `POST` (`{address}`); 202, 400 (not an internet address), 403 (guardrails, blocked, not in the last look), 409 (busy), 503 (not started).
- **2.61 (2026-11-11)** — **The Traffic tab reads as three parts, and Network Settings is five groups.** (1) *Traffic.* `TrafficReport` is a summary (the sentence, the four totals sent / received / to the internet / on this network, and the per-second chart), one **Where it went** panel with a Places / Operators / Countries switch (`TrafficWhereView`; the last two only when some traffic went to the internet), and a **What it was** panel (the kinds as filter chips over the conversations, twelve first). Places are three lists, `placeGroups`: on the internet (operator and country under each), devices on this network (the inventory's name under each) and shared addresses (broadcast, multicast); each row names the kinds of traffic it had (`kindsByAddress`) and opens the place's detail. The owner-table card moved below the report. (2) *Settings.* `NetworkSettings` takes a `group` prop from the address (`/network/settings?group=`, `NETWORK_SETTINGS_GROUPS`, default `scanning`): **What to scan** (allowed networks, scan limits), **Watching** (device checks, decoys, router log, router DNS, nearby, Wi-Fi look-alikes), **Outside services** (internet view, footprint, known-bad names), **Downloaded data** (vulnerability, Ubuntu), **Privileged helper**. `toNetworkSettings(group)` opens one; a module's "settings" link and the Traffic "Open Settings" button open the group that holds their card (`MODULE_SETTINGS_GROUP`); `#scan-time` stays in the first group. (3) *Cities.* An optional second table, DB-IP Lite City, is turned while it downloads into one index file (`core/netaudit/ipplaces`, ADR-0044) that is searched on disk: no memory cost. `TrafficOwner` gains `region` and `city` (empty until the table is held, and only on an owner IPtoASN found); the owner line reads "GOOGLE · Mountain View, California, United States". Routes `GET/DELETE /admin/api/netaudit/destination-places` and the step-up `POST .../destination-places/download` mirror the owner table's; the Traffic tab's data card is drawn twice (`DestinationDataCard table="places"`) and shows the DB-IP credit and the "approximate" note.
- **2.60 (2026-11-11)** — **Problems link to where they are, and the Traffic page says who runs a destination (v0.71.0; Constitution I.13 amended, ADR-0043).** (1) *Links.* `toFinding(key)` and `toDeviceFindings(address)` (`router/routes.ts`) open the Findings tab with `?finding=<key>` or `?device=<address>`; once the report is drawn the page scrolls to the first match and marks the matches for three seconds (`useFindingFocus`, `[data-flash]`, rows carry `data-key`), and says "That problem is not in the latest report any more" when none matches. Attack-path steps, fixed and returned rows and audit rows of the Timeline, the Overview's Problems figure and standing card, a device row (a "N problems" link beside the row, not inside its button) and the Traffic detail of a device on this network now link there; the open problems by device come from the latest report (`useDeviceProblems`, provided once by `NetworkView`). (2) *Traffic.* `HostTraffic` gains `owners_used`, `owners` (by holder, at most 8) and `countries` (at most 12); a destination and a conversation gain `owner` (`asn`, `name`, `country`) and `name_from` (`dns` or `tls`). Holder names are text from a public table and are shown as text only. (3) *Routes.* `GET /admin/api/netaudit/destination-data` answers `ranges`, `loaded_at` and `source`; `POST .../download` (step-up) fetches the table from the two fixed `iptoasn.com` addresses and answers with the new status, 502 with the reason when it fails (the held table stays); `DELETE` forgets it. Code: `core/netaudit/ipowners`, `core/netaudit/hosttraffic/{tls,owners}.go`, `capture/filter_host.go`, `DestinationDataCard.vue`, `TrafficWhere.vue`. Not run on vertex.
- **2.59 (2026-11-10)** — **A Mac lists its own open ports.** The host look reads macOS's socket tables in process (sysctl, no program, no unconfined opt-in) and makes `new_listener` findings as on Linux; protocol and port only, never loopback, never this program's own sockets, no UDP port in the dynamic range. A table it cannot read (an unknown layout, a refusal) is "ports not checked", worded in the report as "it could not list them", never an empty answer.
- **2.58 (2026-11-10)** — **A deep check keeps and shows its warnings.** The stored deep check and `POST /admin/api/netaudit/deep` carry `warnings` (omitted when none): fixed sentences from the program about the run itself, such as a closer look at a port that did not work, shown above the findings in the result. `testssl.sh` is found under the name `testssl` too (Debian and Ubuntu), and a closer look whose file offers no protocol at all is treated as not having reached the service, never as clean.
- **2.57 (2026-11-09)** — **A missing optional program says so and what to run.** `GET /admin/api/netaudit/readiness` gains the notice `testssl_missing` (never a requirement: the deep check works with nmap alone) carrying the install command for this OS as a copy fix; the readiness banner shows it as a note with the command and a copy button, and the deep-check dialog, which says exactly what will be sent (Constitution II.3), says **about 60 connections** when `testssl.sh` is missing or unknown (with the command to install it) and **a few hundred connections, at most 3 services** when it is installed. A readiness answer that is malformed reads as unknown, never as installed. SPEC-006 is unchanged.
- **2.56 (2026-11-09)** — **The Traffic tab knows a look is running, and its detail panel knows the device.** `GET /admin/api/helper` gives each action `running` (true while a call of it is in flight; omitted when false). A Traffic page opened or reloaded during a look shows it as running, refuses a second press, checks every 3 seconds and shows the result when it ends. The place panel on that page gives the helper scan buttons the device's MAC and its kept scan, so the clear buttons show there as on a device row. SPEC-006 is unchanged.
- **2.55 (2026-11-09)** — **A calmer Findings tab, and a Traffic tab for this computer (v0.67.0; Constitution I.13, ADR-0040).** (a) **Findings (Simple):** the problems are split into **Needs you** (a kind whose worst place is medium or worse, or any kind with a new or changed place) shown in full, and **Notes** (the quiet rest) folded to one card per kind, with an "N notes" heading; the top sentence counts only what needs the reader. A kind with several places says the line they all share once, names each place by what the person calls the device (or its maker) beside its address, and offers **This is fine for all N** (one note and one time for all). A **By kind / By device** switch (remembered per person) lays the same findings out one card per device. Advanced keeps its pills and gains the names and the accept-all button. (b) **`phone_home_around_dns` is no longer a finding.** A device that is online and has asked the router's DNS for nothing for a day cannot be told from a phone with private DNS, a browser with secure DNS or a device the router never logs (vertex showed nine at once); it is `dns_silent` on the device (`GET /admin/api/netaudit/devices`) and shows as a quiet "Not heard on router DNS" tag with its harmless reasons on the Devices tab. The next audit after the upgrade lists those findings as gone (a change, not a regression). (c) **Traffic tab** (`/network/traffic`): **Listen now** asks the helper's `capture_host` (`POST /admin/api/helper/capture_host`, step-up, off until switched on in Settings and listed by the install: re-run the install command) for up to 60 seconds of this computer's own traffic and shows, from `GET /admin/api/netaudit/host-traffic` (the last summary, or `{"summary": null}`), one sentence, the ten biggest places (by name when a DNS answer gave one), the kinds of traffic as shares, bytes a second as an SVG chart, and the 24 biggest conversations; it says when the figures are estimates (sampled), partial (a limit or a cut run) or lost frames, and when it cannot listen (not Linux, helper missing, not ready, action off) with the one page that fixes it. It makes no finding. SPEC-006 is unchanged.
- **2.54 (2026-11-09)** — **The router check is made by the Network stack (v0.66.0; ADR-0038).** What the operator sees is unchanged: the same `upnp_enabled`, `upnp_forward` and `internet_exposed_port` findings with the same words, severity, ports and keys (pinned by the existing `RouterCheck` tests and, through the whole stack path, `TestNetworkStack_ARouterThroughTheSensorIsTheSameFindingsAsBefore`), so no acknowledgement or fix is lost. What changed: the stack's `upnp` package makes the discovery datagram, the description-page request and the control-address calls only through the scoped dial, so every connection is checked against the declared scan scope at the moment of connecting (`TestNetworkStack_TheRouterSensorNeverDialsAnAddressOutsideTheDeclaredScope`); the router's internet address comes back in the same look, and only while the Internet view is on; only flags, numbers, addresses and problem ids leave the stack, and the core words every reason (`netaudit.RouterProblemWords`) and drops any forwarded port it cannot trust. Two small differences: the message the report gives for a router it could not read no longer carries the network error or the router's own error code (a fixed sentence per reason), and the requests no longer ask for compression. The Nearby card still uses the core's small `upnp` package until Nearby moves.
- **2.53 (2026-11-09)** — **The web and certificate checks are made by the Network stack (v0.65.0; ADR-0038).** The same module, the same 24 fixed checks, and findings with the same words, severity, versions and keys (pinned by `TestWebFindings_AreByteIdenticalToWhatTheyWereBeforeTheMove`, the existing certificate tests, and `TestNetworkStack_AWebPageThroughTheSensorIsTheSameFindingAsBefore`), so no acknowledgement or fix is lost. What changed: the stack's `webprobe` connects only through the scoped dial, so every connection is checked against the declared scan scope at the moment of connecting; only a check id and, for a secure service, dates and protocol numbers leave the stack, and the core owns every word. **Two behaviours differ, on purpose.** (1) The checks now honour the Guardrails local-network switch, as the UDP checks always did and as the module's "blocked" state on the Modules screen already said: with local network access off, the nightly report says "the web checks could not run (… local network access is off in Guardrails)" and records the module as failing, where before they ran on the declared scope alone. A deep check run in that state stores its result without the web and certificate findings. (2) A plain request is written on the connection and read back without the HTTP client library, so it no longer asks for a compressed answer; a device that answers only compressed pages would show no match. The run is still refused as a whole, before anything is sent, for a target outside the declared scope, too many targets or no time limit.
- **2.52 (2026-11-09)** — **The nightly UDP questions are asked by the Network stack (v0.64.0; ADR-0038).** What the operator sees is unchanged: the same module, the same two questions, the same findings with the same words, keys and severity (pinned by `TestUDPChecks_TheFindingsOfAnAnswerAreByteIdentical` and, through the whole stack path, `TestNetworkStack_AnAnswerThroughTheSensorIsTheSameFindingAsBefore`), so no acknowledgement or fix is lost. What changed is who asks: `stacks/network/udpchecks` sends the datagrams through a new SDK port, the scoped dial, which applies the declared scan scope before the guarded dial for every datagram (`TestNetworkStack_TheUDPSensorNeverDialsAnAddressOutsideTheDeclaredScope`); the core asks the stack through an optional `Looker` method with typed addresses and ports and gets typed pairs back, and keeps the carry rule, the replacement of a helper-kept finding and the switch. A night the stack cannot be asked (it did not start, or took more than three minutes) finds nothing and keeps every earlier UDP finding of the devices it meant to ask, as a night of silence does.
- **2.51 (2026-11-09)** — **OS guesses on a device with no open port are demoted, not only noted (v0.63.0).** Supersedes the display half of 2.47. In `DeviceProbe`, when the device's last port scan found no open port, the "little to go on" warning now comes first, the guesses are muted and the percentage is left off (a percentage from such a scan is not evidence; the owner's Espressif devices were guessed at 92 to 96%). A device with an open port is unchanged: guesses in the normal colour with their percentage. The data and its storage are unchanged. The Router DNS check's Playwright mock now carries `finding_enabled`, and the card's Advanced switch is checked in both states and at phone size.
- **2.50 (2026-11-09)** — **A stack offers findings by id (ADR-0036), and a burst of failed logins says where from (v0.62.0).** `ModuleSpec.Finds` declares the finding ids a module may offer and `Stack.Findings` is pulled by the nightly report; `stacksdk.StackFinding` has typed fields only (id, device, count, host names, since). The core words and rates each finding from its own table (`netaudit.StackFindings`), drops an id the module did not declare, a subject that is not a private address, a count out of range or a name that is not a plain host name, and reports a device only when this run scanned it. The first user is `dns_router_differs` (medium): offered only when the operator has switched on `dns_check_finding_enabled` (Advanced, on the Router DNS check card; off by default) and the check is on, and only after `dnscheck.DifferRun` (2) informative checks in a row whose answers share no address, the newest less than 24 hours old. A match ends the run; a check that could not compare is skipped. A stack that errors or is slow (5 s) adds nothing and the report says so. The failed-login finding adds how many failures came from this network, from the internet and with no address, and the three busiest source addresses, read from the binary address field of `btmp` (never the name or host text; Constitution I.10 amended, proposed).
- **2.49 (2026-11-09)** — **The Listen card counts events and says who announced what (v0.61.0).** Identical frames within 100 ms count once (`repeated_copies` says how many were folded; `frames` and the busiest second still count every frame heard), because an access point or mesh repeats one Wi-Fi broadcast in a burst of copies (seen on vertex: each ARP broadcast arrived four times). The service marks each announced IPv4 address outside every range the listened interface has itself (`claims[].off_network`, `off_network_addresses`; none marked when the link's own ranges are unknown): the kernel hands the capture a VLAN-tagged frame without its tag, so an address from another network (a tagged VLAN whose broadcasts reach this link) is the only sign. The card lists the claims (MAC, IP, whether it announced itself) in a fold and shows a note, worded as "a reason to look", for off-range addresses. The helper, its filter and the wire format are unchanged.
- **2.48 (2026-11-08)** — **Listen on this network: the helper's `capture_window` (v0.60.0; Constitution I.11 unchanged, it already names this action).** A third helper action (`POST /admin/api/helper/capture_window`, step-up, off until switched on in Settings and listed by the install: re-run the install command). The card **Listen on this network** (Network, Devices, Advanced; shown only when the helper is ready and the action is on) has a **Listen for 60 seconds** button and says plainly that it is a snapshot of broadcast and multicast frames on this computer's own link, not monitoring. The body is empty: the service picks the interface the default route leaves by. The helper runs its own binary as the packet reader under the file jail: a fixed filter (ARP, DHCP, mDNS, IPv6 neighbour discovery) attached **before** the socket is bound, 64 bytes of each frame, at most 4,096 frames, no promiscuous mode, nothing sent. The service decodes the records and reads the headers (`core/netaudit/framewire`) into typed counts, the ARP address claims (at most 64), the Ethernet sources of DHCP replies (at most 8), the busiest second, kernel drops and why the window ended; `GET /admin/api/netaudit/capture-window` returns the last summary (`null` before the first). It makes **no finding** and stays out of the audit report and every prompt. A DHCP server identifier cannot be read: DHCP options start at byte 282 of a frame and 64 bytes are kept (I.11), so only the source address of a reply from port 67 to 68 is used. The summary is kept in the core (`network-capture-window.json`, removed by a factory reset), not in the Network stack: S6 moves it. **Not run on a real link yet.**
- **2.47 (2026-11-08)** — **OS guesses on a device with no open port are marked unreliable (v0.59.1).** A device row whose last port scan found no open port shows, under its kept OS detection guesses, "This device showed no open port, so the scan had little to go on. Treat these guesses as unreliable, whatever the percentage." (`DeviceProbe`, prop `noOpenPorts`). The guesses and the plain "No guess" sentence are unchanged. Found on the owner's network: two Espressif devices with no open port were guessed as a doorbell, a lighting controller and an internet radio at 92 to 96%.
- **2.46 (2026-11-08)** — **Nightly UDP checks (v0.59.0; Constitution I.12).** A new module, **UDP checks, nightly** (Test layer, off by default, step-up, needs the
  LAN guardrails), asks each live IPv4 device the audit scanned two fixed questions through the guarded dial: an SNMPv3 engine discovery (no community string) on UDP
  161 and a unicast UPnP search on UDP 1900, at most 64 devices a look and four at a time. An answer in the expected form makes the same `udp_service` finding a helper
  scan makes (SNMP medium, UPnP low) with fixed words and no date, so a standing finding does not read as changed each night; a nightly answer replaces a helper-kept
  finding for the same device and port. Silence is unknown: an earlier finding for a device and port that was asked and did not answer is kept, never resolved. A
  device that speaks only SNMP v1 or v2c is missed. The setting is `netaudit.udp_probes_enabled`; the module's switch is the usual module switch, so no route or card is
  new. Code: `stacks/network/udpchecks` (moved from `core/netaudit` in 2.52), `core/netaudit/udpfindings.go`.
- **2.45 (2026-11-08)** — **UDP scans from a device row, and findings from their kept result (v0.56.0; Constitution I.11 unchanged).** An open device row on the
  Devices tab has a UDP scan and an OS detection button when the privileged helper is installed, ready and has the action on (each press asks for the passphrase;
  `POST /admin/api/helper/scan_udp` and `/os_detect` answer `parsed` beside the raw bytes, or `parse_error`). The last result is kept on the device with its time
  (`udp_ports`, `udp_scanned_at`, `os_guesses`, `os_detected_at` in `GET /admin/api/netaudit/devices`), also when nothing answered. The nightly audit gives a
  `udp_service` finding (`udp`, SNMP 161 and TFTP 69 medium, UPnP 1900 low) for a kept port that **answered** (`open`; `open|filtered` and the OS guess never make one). The operator can clear a kept result (`PUT /admin/api/netaudit/devices/{mac}` `{"clear_probe": "udp"|"os"}`, not step-up, like accepting a finding); clearing the UDP result removes its finding, and a new scan replaces the result as well.
  The words are fixed in code; nothing nmap or the device sent reaches the finding. It stays while the kept result does, whether or not the device was scanned that
  night. The Devices tab says how many devices have a kept UDP scan and how old the oldest is, so a device never scanned does not look clean. The audit itself never
  calls the helper.
- **2.44 (2026-11-06)** — **A certificate that signed itself is now recognised when it is an ordinary leaf (v0.55.2).** The *A secure web page on this device uses a certificate it signed itself* finding looked for a certificate that could act as a CA, so the usual self-made device certificate was never reported; it now compares the certificate's signature with its own key, and also counts an old SHA-1 certificate that names itself. A certificate issued by a private or public CA (the router's own root, Google's Chromecast CAs) is not self-signed and is not reported.
- **2.43 (2026-11-06)** — **The Wi-Fi look-alike check (v0.55.0; Constitution II.3 bullets proposed, ADR-0031).** A new module **Wi-Fi look-alikes** (Discover layer, off by default, not step-up, sends nothing) tells you, as a message and a bell entry labelled "Wi-Fi", and as one finding in the nightly report, when an access point advertises your own Wi-Fi network's name from a hardware address you have not confirmed, which is how a fake copy of your Wi-Fi catches devices. Network → Settings gains a **Wi-Fi look-alikes** card: type your network's name(s), press **Look now** to list every access point that uses the name with its address, signal and security, tick the ones that are yours (the router, a mesh node, each band) and press **These are mine** (this asks for the passphrase, as does **Stop watching**); a name with nothing confirmed is not judged yet. It reads the list this computer's own NetworkManager already holds by running `nmcli` in the sandbox with no network and no scan; only your own network's name and addresses are kept, never the neighbours'. It needs `nmcli` (the `network-manager` package) and says so in the module's line when it is missing. The alert kind `wifi` is labelled "Wi-Fi". Settings → Security gains the switch **Let programs use Unix sockets** (off by default; programs the agents run are refused them, SPEC-006 1.9) with what the host enforces beside it and a row in Effective enforcement; the page keeps the value through every save.
- **2.42 (2026-11-06)** — **Certificate checks, encrypted-DNS names, failed logins to this computer, an address watch for Important devices, and every module says what it does (v0.54.0; Constitution I.10 and clauses of I.8 and I.9 proposed).** The **Web checks, nightly** module is now titled **Web and certificate checks, nightly**: besides the web pages it makes one handshake with each secure service and reports a certificate that has expired or is about to (the same two findings nmap's script makes, with the same words, one finding for both), one that signed itself (**new, low**), and a service that still accepts TLS 1.0 or 1.1; no certificate text is shown. The **Phone-home watch** adds one finding for a device that asked for a public encrypted-DNS server (it may be sending its lookups around the router); it is never a message. A new Listen-layer module **Failed logins, this computer** (off by default, not step-up) counts failed logins from the system's own record and tells of ten within ten minutes, with a nightly finding; it needs the `utmp` group on the service (ADR-0030) and its readiness line says so when it is missing. The **Presence check** now also tells of an address held by a device marked Important that another device takes (even an approved one), and of a hardware address answering for several addresses (once per set). The Modules tab, the Overview and the findings explain themselves: every module tile folds **What it does** (what it watches, what it never does, where its results appear, and a link to its Settings card), the Overview opens with one line, "14 of 16 protections are watching", that lists what is off and what each would watch, each problem card says which module found it and whether that module is on, the layers are named for what you want to know (Who is on the network, What the network says, Look closer, What the internet sees, Decide what to fix, Reach you), and the Help lists what each switch does, all read from one description in the server (`stack.About`). The alert kind `login` is labelled "this computer".
- **2.41 (2026-11-06)** — **The router's log now also reaches the nightly report (v0.53.0; Constitution I.8 text proposed).** Three findings to review: *Someone failed to sign in to the router's web page again and again* and *Many devices were disconnected from the Wi-Fi at once* (each when the alert's burst happened in the last day, on the router's address), and *A device keeps being disconnected from the Wi-Fi* (a hundred disconnects of one device in a day, on the device's address; low). The program now keeps each disconnected device's hardware address in memory for a day (at most 256) to count them, and also reads these lines from the router's mesh nodes (any private address in the house).
- **2.40 (2026-11-06)** — **The router's log now also tells of a burst of failed router sign-ins or Wi-Fi disconnects (v0.52.0; Constitution I.8 text proposed).** When the Router log module is on, five failed sign-ins to the router's web page within ten minutes, or twenty Wi-Fi disconnects within a minute, send one message in fixed words (no address, no device; at most one of each kind an hour) to the alert log, shown as "router log" in the bell. Nothing is stored: the program keeps the times of the last few lines and drops the rest. The figures come from the owner's capture of 2026-11-06 and may be tuned.
- **2.39 (2026-11-06)** — **The web checks run in this program's own code (v0.51.0, ADR-0029; Constitution sentence proposed).** nuclei needs executable memory, which the service's systemd unit forbids on purpose, so it could not run on the real computer. The **Web checks, nightly** module (Test layer, off by default, step-up) stays, now asking each web page 24 fixed questions with plain GET requests, nothing downloaded; the **Web check templates** card in Network → Settings is gone, and the module needs only the LAN guardrails. The `web_exposure` finding and the deep-check step stay. A module that is on and whose latest run failed now shows as **stopped** at once (and is told once), and one that has not worked for three nights does too: the Web checks are the first to use this; entries 2.35 and 2.38 below describe the nuclei version as it was. The report's unreadable-places note now names the folders and the reason, a folder the service cannot open counts once, and a failed program's note carries more of its error.
- **2.38 (2026-11-05)** — **Review fixes for the phone-home watch, the web checks and the known-bad list (v0.50.1).** A device is told of new places or a steady beat at most once
  a day (the nightly report still lists every one; a name on the malware list is always told at once). The Phone-home watch now has a health line like the router log: it shows as
  stopped after a day with no DNS line from the router, and the stop message says to check that the router logs DNS queries; Network → Settings → Router log says how to switch that on
  (Asuswrt-Merlin). The watch is bounded smaller (128 devices, 256 names each, 16 recent times), the web checks inside a deep check stop after three minutes, a result cut at the size
  limit is said to be partial, a known-bad list over 8 MiB is refused instead of cut, and the Modules tab asks each module's readiness once.
- **2.37 (2026-11-05)** — **Known-bad names (v0.50.0, plan `stack-modules-and-new-detection`; Constitution I.8 sentence proposed).** Network → Settings gains **Known-bad names**:
  a link to abuse.ch where the free list address is made, a short how-to, a hidden field for that address (kept encrypted, never shown again, saving it asks for the
  passphrase) and a Download button with a line saying how many malware host names are held and when. A new module **Known-bad names** (Listen layer, off by default, needs the Phone-home
  watch) turns a device asking for a listed name into a high finding in the nightly report and an immediate message ("calls out"). The comparison happens on this computer.
- **2.36 (2026-11-05)** — **Phone-home alerts and DNS line counters (v0.49.0, plan `stack-modules-and-new-detection`).** While the Phone-home watch is on, a message (and a bell entry
  labelled "calls out") says when a device asked for a name it had not asked for in its first week, or asks for a new name at a steady beat: the device's address and up to five names,
  once per set of names. Network → Settings → Router log shows, in Advanced, how many DNS lines were read, how many the limit turned away and the busiest second.
- **2.35 (2026-11-05)** — **Phone-home watch and web checks (v0.48.0, plan `stack-modules-and-new-detection` P3 and P4; Constitution I.8 and II.3 amended).** Two new
  modules on the Modules tab: **Phone-home watch** (Listen layer, needs the router log, off by default) remembers which DNS names each device asks the router for, and the nightly
  report gains findings for a name a device asked for for the first time after its first week, a new name asked for at a steady beat, and a device that is online and never asks the
  router's DNS (a Chromecast does this on purpose, so each can be accepted); **Web checks, nightly** (Test layer, off by default, needs the passphrase, blocked with a plain reason
  until nuclei is installed and its templates are downloaded) runs a reviewed list of 24 web page checks against the web pages the audit found, and the operator's deep check of
  one device runs them too. Network → Settings gains **Web check templates**: how many reviewed checks are on this computer and one button that downloads them (nothing else does).
  New findings: `phone_home_new_place`, `phone_home_beaconing`, `phone_home_around_dns`, `web_exposure`.
- **2.34 (2026-11-05)** — **Attack paths (v0.48.0, plan `stack-modules-and-new-detection` P2).** Network → Overview gains **Ways in that matter**: at most three
  paths, each read top to bottom (where it starts, the weaknesses on it with their ports, what it ends at, the one fix and, when it breaks more than its own path, how
  many), built from the last audit's real findings by fixed rules; a path of accepted findings stays, dimmer and marked "accepted". No path comes from an open port alone;
  the ends are this computer, the router and any device marked important. A device row's open details gain **Mark as important** / **Not important** (it approves
  nothing). With no path the card says so. The nightly report gets the same section in fixed words. A new module, **Attack paths** (Understand layer, sends nothing,
  on by default), is switched on the Modules tab.
- **2.33 (2026-11-05)** — **Stacks and modules (v0.48.0, ADR-0028, plan `stack-modules-and-new-detection` P1).** The navigation group
  **Modules** is renamed **Stacks** and holds **Network** and a new **Agents** page (`/agents`, tabs Activity and Modules). Each stack's
  **Modules** tab (`/network/modules`, `/agents/modules`) is the one place its modules are switched: layers are drawn top to bottom (numbered from
  the bottom, 01), each module is a tile (a row on a phone) with its name, one line of purpose, a switch and one quiet status line
  ("Working · LAN", "Off · sends a message · needs Presence check", "Blocked · …"), a blocked module is dimmed, and a switch the server refuses
  goes back and says why beside the module. The stack's summary line counts on, stopped and blocked. **Network → Settings loses every switch**:
  the weekly summary and daily check-in panel is gone, and each card (new-device check, scan on arrival, device names, IPv6, decoys, router log,
  Internet view, DNS check, Nearby) says "Switched on/off" with a link to the Modules tab and keeps its details (interval, address, URL, names,
  problems, the explanation under "More about this"). **Settings → Safety → Agent activity moves to Agents → Activity** (lock down is the page's
  first panel); an agent alert on the bell leads there and badges the Agents entry. The Agents stack's two parts, **Agent activity** and the
  **Secrets pass**, are modules that can now be switched off (settings.yml `agents:`, stored as `activity_off` and `secrets_pass_off`, so an
  install with nothing stored keeps both on); switching either needs the passphrase. API: `GET /admin/api/stacks`, `GET /admin/api/stacks/{stack}`,
  `POST /admin/api/stacks/{stack}/off` and `/on` (2.70, 2.71), `PUT /admin/api/stacks/{stack}/modules/{id}` `{"enabled": bool}` (404 unknown, 400 without `enabled`, 403 `reauth_required` without the
  passphrase for a step-up module, 409 naming the need when a module is switched on while one it needs is off, 200 with the stack and the modules
  the change left waiting). The old per-feature routes stay for their details and keep their step-up.
- **2.32 (2026-11-05)** — **Protect this program, watch its agents, calmer findings (v0.47.0, plan `security-self-protection-and-agent-watch`,
  ledger 2026-11-05).** Network → Findings: three or more kinds of problem start folded to their titles (two or fewer stay open), the fix is
  said once (the guide's steps when there is a guide, the one line when there is not), a place row on a phone is its name, its evidence and
  quiet text actions under them, and below the problems each list (ports to look at, marked as fine, gone since last time) is one folded
  section with its count; "marked as fine" names the check and the place, never the evidence; the "Seen in total" line is gone (the meta line
  says the counts once). Network → Devices → Nearby: a row no longer repeats its group's "heard" tag and shows at most two
  services in one quiet line (the rest in the detail it opens); on a phone Advanced shows these rows instead of its table, whose service
  column was a letter or two wide, and keeps its Copy button. The Overview tile is **Problems**: the check findings the operator has not accepted, with "N serious · M open ports"
  (it counted open ports and accepted findings before, so it said 50 where the Findings tab said 9). Network → Settings: "Regular messages"
  holds the weekly summary and a new **daily check-in** switch. The audit names this program's own model server
  (`own_model_server_open`) instead of the generic AI-server finding. Settings → Safety → **Agent activity** (new section): **Lock down**
  (step-up; automations do not start, agents lose the terminal, every network tool and MCP tools, connector messages are dropped, every other session
  is signed out, optionally every script token revoked; lifting it changes nothing back because nothing was changed) and the agent record
  (refused tool calls, approvals asked, a stable automation's new fetch host, keys found in files agents wrote), newest first, ten shown, one
  line each. New alert kind `agent` (leads to Agent activity). Sign-in → Exposure adds `model_server_open` and `token_unused`.
- **2.31 (2026-11-04)** — **Network detection and prevention (v0.46.0, plan `network-detection-prevention-next`, ledger 2026-11-04).**
  New alert kinds in the bell and the alert log: `monitor` (a Network part that is switched on stopped working: the presence check, the
  router-log listener, a day with nothing from the router, the DNS comparison, the decoys, or two nights with no audit; one alert per stall,
  leads to the Network overview) and `sign_in` (an address locked out of the admin sign-in, or a sign-in from an address that never signed in
  before; no address in the text, at most one per kind every five minutes, leads to Settings → Sign-in & access). New findings in "This
  computer": `monitor_stalled`, and on Linux `host_preload`, `host_extra_root` (reported while present), `host_new_login_account`,
  `host_new_admin`, `host_new_kernel_module`, `host_new_setid` (compared with the first look, accepted like a new open port); macOS says the
  accounts were not checked. `device_incident` (high) on a device that touched a decoy and is also new, mis-classed, took over an approved
  device's address or opened a port. The firewall-off finding's guide is now a ufw plan built from this computer's listeners and scan networks
  (SSH first, ports it cannot name listed without a rule). Network → Settings → Devices gains **Scan new devices when they arrive** (off;
  `GET`/`PUT /admin/api/netaudit/follow-up-scan`, `PUT` step-up; its result is a `follow_up` alert). `DELETE /admin/api/netaudit/decoys/touches` is now step-up. The Internet
  view's details say it covers the IPv4 address only.
- **2.30 (2026-11-04)** — **Network module review fixes (v0.45.1, ledger 2026-11-04).** No new screen or route. Behaviour the operator can see:
  the router's refused-attempt counts are written every five minutes by a timer and once more at shutdown, so the Overview figure and the
  Timeline no longer wait for a later drop and survive a restart; a scan that touches every decoy sends one message, a touch inside the
  five-minute window is told when the window ends, and a failing connector is retried at most every five minutes (it was retried at the
  next touch); the host's own connections to a decoy are recognised on a server that may not list its interfaces; the Timeline summary and
  the audit's pre-flight agree on which models are local; a DNS-check cycle stopped by shutdown logs nothing; the program-file check ends
  when a run is stopped but keeps its own three minutes when the run is near its time cap; the Nearby card stops polling when it closes.
- **2.29 (2026-11-04)** — **Packages behind a security fix** (plan `network-attempts-integrity-timeline` P6;
  [ADR-0027](../decisions/ADR-0027-installed-packages-are-judged-against-canonicals-usn-oval.md)). Network → Settings gains an **Ubuntu security data** card:
  "Download notices" / "Update notices" fetch Canonical's USN OVAL file for this computer's release (about 1.3 MB, from `security-metadata.canonical.com` only,
  one click, nothing automatic), and "Delete data" (step-up) removes it; the card says when it is not Ubuntu, how old the data is, and that fixes only Ubuntu
  Pro installs are not counted; Advanced adds the counts and the build date. `GET /admin/api/netaudit/ubuntu-data`, `POST .../ubuntu-data/update`,
  `DELETE .../ubuntu-data` (step-up). With data held for this release, the nightly audit compares `/var/lib/dpkg/status` with it (dpkg version ordering, notices
  under 48 hours old not counted) and gives one `host_packages_vulnerable` finding in "This computer": the number of packages and flaws, up to ten names, high
  when a flaw is on CISA's exploited list, medium for a critical or high flaw, low otherwise. A package list that cannot be read keeps the earlier finding.
- **2.28 (2026-11-04)** — **Device kinds** (plan `network-attempts-integrity-timeline` P5). A scanned device that looks like a camera, printer, media
  player or smart-home device, judged from its maker (the bundled registry, whole words only), its open TCP ports and the service types Nearby heard it
  announce, and that has remote login, Telnet, file sharing, remote desktop or screen sharing open, gets one `class_mismatch` finding (medium) that
  lists each such service, with a fix guide. A device whose signals name two kinds, or none, has no kind. Types shared with computers and phones (AirPlay,
  Spotify Connect, SMB) never name a kind. It appears in the existing per-device findings; accept it to say the service is intended.
- **2.27 (2026-11-04)** — **Router refusals** (plan `network-attempts-integrity-timeline` P2; Constitution I.8 amended and
  [ADR-0018](../decisions/ADR-0018-router-log-only-wakes-the-presence-check.md) amended, owner-approved). The router log listener also counts the
  router's `kernel: DROP` lines for packets from the internet (public IPv4 source; protocol and destination port only, no address or line kept)
  into a bounded counter that adds a day's total and ten busiest ports to the Network history every five minutes (`NetworkDay.blocked`,
  `blocked_ports`). Shown as figures only, never a finding or an alert: the Overview gains "Refused at the router" (only once counted), the Timeline gains
  a router card ("Refused today", the busiest ports, 14 days, and a folded "What is this number?"), a day row and a Router filter chip, and the summary
  prompt may say how many were refused (a number, no ports). `GET /admin/api/netaudit/activity` carries `router` and `router_blocks` rows.
- **2.26 (2026-11-04)** — **Network header, Timeline tab, Docker wording** (plan `network-attempts-integrity-timeline`, owner-approved
  2026-11-04; [ADR-0025](../decisions/ADR-0025-network-timeline-reads-existing-records-summary-is-local-and-typed.md)).
  (1) **The page header is one row on a phone:** the title, Simple/Advanced and a "?" Help button (accessible name "Help") share a row; the
  page subtitle is hidden below the `sm` breakpoint (`PageHeader` `subtitleHiddenOnPhone`). The audit automation page shares the toolbar.
  (2) **A sixth tab, Timeline** (`/network/timeline`, after Findings): one list, newest first, under Today / Yesterday / date headings, of new devices,
  address changes, alerts, a day's opened and closed ports, the last audit's new and gone findings, and a "possibly related" row when a new
  device appeared within an hour before a decoy touch. Filter chips (All, Devices, Ports, Findings, Alerts) work in the browser; Simple reads
  20 rows, Advanced 100 with each device's addresses. `GET /admin/api/netaudit/activity?limit=&workspace_id=&automation=` builds it from existing
  records and starts nothing. The Overview's "What changed lately" gains "See the timeline". (3) **"Explain this week"** (shown when an audit exists):
  `POST /admin/api/netaudit/activity/summary?workspace_id=&automation=` asks the workspace's model once; the model must run on this machine
  (409 otherwise), the prompt holds no device name, address or alert text, one at a time (429), busy 503, failure 502 with fixed words.
  (4) The listener finding says when Docker has a network on the computer that a published container port bypasses the firewall.
  (5) **A changed program file is a finding** (`host_file_modified`, high, in "This computer"; [ADR-0026](../decisions/ADR-0026-program-files-are-compared-with-the-checksums-dpkg-keeps.md)): the nightly audit compares packaged programs with the checksums dpkg keeps, shows the count and up to ten paths, and never reads a pass that ran out of time as clean.
  Visual specs: `netaudit-header`, `netaudit-timeline` at both widths in both views; `netaudit-host` carries the new finding.
- **2.25 (2026-11-03)** — **Nearby** (plan `network-nearby-discovery`, owner-approved;
  [ADR-0024](../decisions/ADR-0024-nearby-discovery-two-multicast-datagrams-bounded-replies.md), Constitution I.9 proposed).
  (1) The Network **Devices** tab gains a **Nearby** card under the device list: Simple is one summary line ("N devices heard, M need
  a look. Last checked …"), **Check now**, a problem pinned above the list with its guide behind a **Fix** button, and a row per device
  (best name, what it **advertises as**, status, service chips); Advanced is a table of the raw facts (service types, UPnP device
  type, ports, address, name source, last heard) and **Copy the results**. A row opens its details beside the list on a wide
  screen and in a bottom sheet on a phone; on a phone the filter is one select. Statuses are Needs a look, New (the device list's
  own flag), Heard in the last look, Not heard in the last look; never "offline" or "gone". States: off, never run, running, nothing
  heard, failed (fixed reasons), empty filter. (2) **The switch is on the Network Settings tab** (card "Nearby devices", step-up),
  as ADR-0022 requires; the Devices card points there when Nearby is off. (3) Everything a device sent is shown as plain text, with
  control and direction-reversing characters stripped; findings use fixed wording. New routes: `GET/PUT /admin/api/netaudit/nearby`,
  `POST /admin/api/netaudit/nearby/look`.
- **2.24 (2026-11-02)** — **Modules group and a calmer Network page** (plan `network-modules-redesign`, owner-approved;
  [ADR-0022](../decisions/ADR-0022-modules-is-the-navigation-group-for-feature-areas.md)). (1) Navigation gains a **Modules**
  group, an expandable heading in the sidebar (open by default, the fold remembered, always open while a destination inside it
  is) and a heading in the phone's More sheet; **Network** is its first destination and moves into it. The routes stay.
  (2) The Network page has five tabs, **Overview, Devices, Findings, Audits, Settings** (`/network`, `/network/devices`,
  `/network/findings`, `/network/audits`, `/network/settings`). **Settings → Safety → Network scan is removed** (no redirect:
  the product is new); its content, and every switch of the Network page (new-device check, device names, IPv6, decoys, router
  log, internet view, DNS check, weekly summary), is the Network **Settings** tab, and every link that
  pointed at it (the readiness banner, the scan-time shortcut, the scan summary, a failed audit) points there. The server still
  names the old section `network-scan` in a requirement's fix; the UI reads it as the Network Settings tab. **Audits** holds the
  audit list and the one way to make another (Advanced adds **Add another audit** and the recent runs with how long each took).
  (3) **Simple or Advanced** and **Help** sit once in the page header and mean the same on every tab; Advanced only adds in place.
  (4) **Devices** is a search box, filter chips (All, Needs a look, Online, Offline, Unnamed, each with its count) and three
  collapsible groups, Needs a look, Online and Offline; a device is one row (name, address, status) that opens in place, and a
  device that needs a decision starts open and is never hidden. The IPv4/IPv6 tabs are gone: an IPv6-only device is listed by its
  IPv6 address. "Online" means seen in the last 30 minutes (the server stores when a device was last seen, not whether it is
  there). Groups are by status, not by device type: a device has no type or vendor on the server. (5) Findings and audit cards are
  one neutral surface; severity is said by the tag inside, with no thick coloured edge. The overview's verdict card offers one next
  step. The Appearance tokens are unchanged: no new colour. (6) The **Findings report** (Network → Findings and an audit automation's Results tab, one component) has one layout: a summary line, underlined parts with counts, and **Collapse all / Expand all**. Problem cards, devices and resolved groups are collapsible cards, all open until folded. A row has its name, its evidence and one aligned action column: the main button (**Accept…** / **This is fine**) and a **⋯** that opens the rest under that row, one at a time (a problem's *I've done this* and *Rescan this host*; a device's *Rescan this host*, *Set as expected* / *Edit expected* / *Remove expected* and *Deep check*). An *unchanged* port says nothing; *new*, *changed* and *accepted* carry a tag. While a scan runs the **⋯** is off with the other buttons. **Notices in this browser is removed** (2.22's opt-in browser notification, which needed the browser's permission): a network alert reaches the person through the bell and the connectors only.
- **2.23 (2026-10-31)** — **Network · Devices: hints and naming** (plan `network-followups`). Under each device the card shows
  the ports it had open at its last completed scan ("Open ports: 22, 80 · scanned 2 days ago"; "No open ports" when a scan
  found none; nothing for a device no scan has finished). A name a device gave when asked can be rejected with **Not this**
  (`POST /admin/api/netaudit/devices/{mac}/dismiss-suggestion`); the same name is not offered again, a different one is.
  When devices have no name, a prompt says "N devices have no name" and **Name them** shows only those (no name, a real
  hardware address, an IPv4 address; a private-address phone or an IPv6-only device is not counted because the
  missing-device check cannot follow it), each with its hints; naming one removes it from the list. The new-device alert
  waits 30 minutes for a device with a private address and tells those that stayed in one message; the weekly summary gains
  "N ports opened and M closed this week".
- **2.22 (2026-10-31)** — **Network alerts on the bell, and Clear list for the decoys** (plan `ARCHIVE/cross-cutting/network-alerts-in-ui`, approved by the
  owner). (a) The bell lists a third kind of item, a **Network alert** (`NotificationItem` = `RunEndItem | ReminderAlertItem |
  NetworkAlertItem`): a device that connected to a decoy, a new device or changed address, and the weekly summary. The row text
  is the exact message sent to the connectors (fixed words; no device name), labelled `decoy`, `devices` or `summary`. Network
  alerts reach the bell whether or not a connector exists; a row says "Not sent to your connectors: none is set up." (or "sending
  failed.") with a link to **Settings → Communication**. A decoy alert that repeats for the same sources is one row ("Raised N
  times"), and a newer alert with the same kind and text replaces the earlier row. Opening a row dismisses it; a Network alert
  is never hidden because the Network page is on screen (its cards do not refresh themselves). They ride the same global run poll
  (`useNetworkAlerts`, no new timer) from `GET /admin/api/netaudit/alerts`; the first good poll only learns where the log stands.
  (b) Decoy services gain **Clear list** (shown only while the list is not empty; asks first; `DELETE
  /admin/api/netaudit/decoys/touches`); it empties the list and lets the next connection alert at once. There is no age expiry
  and no per-source removal. (c) Network · Overview gains **Notices in this browser**: an opt-in switch, kept in this browser
  only, that raises a browser notice with the same words while the tab is hidden. The browser is asked for permission only when
  the switch is turned on; it works while the browser is open and says it does not once it is closed.
- **2.21 (2026-10-31)** — **Network** destination (plan `network-guard-module`, Phase 2). An eighth destination, **Network**
  (`/network`, and `/network/devices`, `/network/findings`), after Automations; it is under More on a phone. Overview:
  one verdict (Quiet, Needs a look, or Not looked at, with the reasons in plain words), four figures (devices, open
  findings, last audit, new-device check) with a 30-day trend, and what changed lately. Devices: the devices card and the
  decoy services, moved from Settings → Network scan. Findings: the last audit's findings (the page picks the first
  security-auditor automation; without one it offers to set one up). Settings → Network scan keeps what may be scanned
  (allowed networks, scan time, confinement, vulnerability data, audit setup) and points to the Network page. The audit
  automation's page keeps the run controls and gains a pointer to Network. The overview is one read endpoint,
  `GET /admin/api/netaudit/overview`, that starts no scan; the page re-reads it every minute only while it is open and
  visible. No other automation page changes. Devices also shows, under a device the person has not named, the name it gave when
  asked ("It calls itself …"): on an approved device with a **Use this name** button, on a new device as information only,
  because naming a device approves it. Devices has a **Suggest names for devices** switch (on by default; `/admin/api/netaudit/device-names`) and Overview a **Weekly summary** switch (off by default; `/admin/api/netaudit/weekly-summary`).
- **2.20 (2026-10-30)** — **Deep check** (network-audit plan 13.J, Constitution II.3 "Intrusive runs"). §II.6: in the Advanced
  view each device has a **Deep check** button. It opens a question that says exactly what will be sent (about 60 TLS
  connections per TLS port; one SSH login with a made-up user name that the device logs; no password guessed), then runs
  one device, shows it as checking and shows the result under the device: problems with their fix and steps, or "No TLS or
  SSH service answered, so there was nothing to check. This is not the same as nothing wrong." A device is held back for ten
  minutes after a check and only one runs at a time. It is a step-up action (§II.9), and Help has a part for it.
- **2.19 (2026-10-30)** — **Sign-in is compulsory** (0.22.0). Until a passphrase exists every page is the setup page (it
  shows the `auth setup-code` command with or without an open code, so the guard cannot loop); the "not set up" banner is
  removed, and a 401 `setup_required` (or `auth reset` under an open page) sends the person to setup, not to a login. The
  status field `required` is now `set_up`.
- **2.18 (2026-10-30)** — **Sign-in** (plan `admin-api-authentication`). §I: "has no account model" becomes **one operator
  credential** (a passphrase) plus named script tokens; there are still no users or roles. New §II.9 describes the
  pages, the 401 handling and the Sign-in settings; §III.2 lists `/login` and `/setup`; §VI says the webhook secret is
  write-only too. The composer draft is kept across the redirect to the sign-in page.
- **2.17 (2026-10-23)** — The chat sends its workspace with every command (`workspace_id` on
  `/admin/api/commands/run` and `/preview`), so **`/run <automation>`** works in the web chat: the preview reads
  "Runs 'x' now", and sending it starts the automation and shows its start line as a toast.
- **2.16 (2026-10-23)** — **Turn commands in the composer** (SPEC-012 1.6). Sending `/research <question>` or
  `/agent <agent> <question>` asks `POST /admin/api/commands/run`; when it answers with a `turn`, the composer sends
  `turn.message` with `turn.agent` and `turn.use_helpers` for that message only (the model and the conversation's agent
  stay as they are), after a warning toast when the reply says why helpers are off. A queued message goes through the
  same path. The command preview under the box says how it would run. Known limit: **Retry** on such an answer reruns
  the stored question under the conversation's own agent, without helpers (the turn's agent is not stored).
- **2.15 (2026-10-23)** — **Settings → Agents** and the rename of "profile" to "agent" in the interface.
  - A General section, **Agents** (`AgentsSettings.vue`), between Runs and Memory & reminders: the list (the user's own
    first, then the built-in ones, each with its summary, what it is the default for and its helper count) beside the
    open agent on a wide screen, one at a time on a phone with a way back. The form is drawn from
    `GET /admin/api/profile-schema`; the server's refusal appears beside the setting it names.
  - Built-in agents are read-only with **Duplicate**; the user's own can be saved, discarded and deleted ("Restore
    built-in" when a file replaces one). Leaving an edited agent asks first; the section reports its unsaved edits to
    the page's guard. Saves go straight to the server (each agent is a file), so it has no shared Save.
  - The picker in Run settings reads **Agent**, the workspace field **Agent for new chats**, the automation form and
    details **Agent**. The API paths, field names and files still say profile (SPEC-012).
- **2.14 (2026-10-22)** — The Helpers row in Run settings links to **Settings → Runs**, where the Helper model is
  chosen, and says what is wrong when helpers cannot run, by `GET /admin/api/helpers`'s `problem`: no model chosen
  (`unset`), the chosen one **removed from the models** (`missing`), or one that is not a cloud model (`not_cloud`).
  The link text follows ("Pick another in Settings → Runs"). In Settings, a helper model that is no longer available
  still shows, flagged "(not available)", instead of a blank dropdown. Nothing else changes when the model is gone:
  helpers switch themselves off, the delegate tool is not offered and the switch is ignored.

- **2.13 (2026-10-22)** — The composer's Run settings gain **Use helpers** (`RunSettings.vue`).
  - **When it shows:** a row under Profile and Model, shown when the selected profile names `delegates`. It is enabled
    when `GET /admin/api/helpers` says helpers are available; otherwise it is shown disabled with "Pick a Helper model
    in Settings → Runs". It is hidden for a profile that names none.
  - **State:** the switch is off for a new conversation, stays on through follow-ups in the open one, and is off for a
    conversation opened from the list (`useAssistant.helpersOn`). When on, the Run settings button reads
    "Research · helpers".
  - **Send:** `use_helpers` is sent only when the switch is on, the profile names helpers and they are available.
  - **Settings:** it relies on Settings → Runs → Helper model (cloud models only) and Helpers at once.
  - **Reads:** the chat re-reads the helpers status whenever it opens (`useHelpers().refresh`).

- **2.12 (2026-10-18)** — One bell for runs and reminders, and a message queue in the composer. (a) The bell
  (`NotificationBell`, formerly `RunNotifications`) lists runs that ended **and reminders that fired or failed**
  (`NotificationItem` = `RunEndItem | ReminderAlertItem`); a reminder also gets a toast and a badge on the Reminders tab.
  Reminders ride the same global run poll (`useReminderAlerts`, no new timer): the first good poll only learns where "now"
  is, the cursor (the newest event time seen) is kept in `usePersistedState` so what fired while the app was closed is
  announced on return and a reload replays nothing; a poll that fails keeps the cursor. On a phone the panel spans the
  screen under the header (anchored to the bell it was cut off at the left edge). (b) While a chat run is live the composer
  accepts a message and **queues** it (one at a time, with Remove; a second asks before replacing). It is sent once, only
  when that run ended as **completed** (`useAssistant.runEnd`, per run token: an error is `failed` even though a completed
  event follows, a stop is recorded when asked, `loading` is not used because fetching sessions toggles it) and the server
  shows no live chat run (checked up to 10 times over 5 s, since it records the end a moment later); in every other case
  (failed, stopped, another conversation or workspace, the chat was not on screen) the text returns to the box as a draft
  with a toast, and is never sent late. Enter and a Queue button beside Stop do this; sending never cancels the run.

- **2.11 (2026-10-14)** — Redesign v2 (plan `cross-cutting/frontend-redesign-v2.md`). The shell is assistant-first:
  **Assistant** leads the navigation, **Workspaces** leaves the sidebar for a single **Workspace** entry (Files, Memory,
  Playbooks, Heartbeat and the workspace's Settings), and a **workspace chip** in the header names and switches the
  workspace the shell opens (the one last used; Settings says "All workspaces"). A compact **Ask** field opens the
  assistant as a column beside any page (a full-screen dialog on a phone); the app opens on the assistant of the workspace
  last used, else the Overview. On a phone a **bottom tab bar** (Assistant, Workspace, Automations, Reminders, More)
  replaces the drawer. **Settings** has six tabs (General, Models, Safety, Connectors, Appearance, System) over the
  unchanged `/settings/<section>` routes. The assistant's message box starts at three lines (16 px on touch) with a small toolbar under it (Commands, which types the `/` that opens the command menu, and Memory, the review of the conversation for memories); a long
  draft opens a full-screen editor on a phone, history and New are one control (the list's open state persists), and
  an answer reads with deliberate spacing. **Look:** areas are separated by tone, not borders, and corners are 6/8 px.
  **Themes:** five more presets (three dark, two light) and an accent picker over any preset. Changes §II.1 (seven destinations, drawer), the retro design
  language of §IV (2 px corners, hairline panel borders) and the preset registration steps of §II.7. One chat is ever
  live; Workspaces closes its chat when left.

- **2.10 (2026-10-12)** — Reminders page management. **New reminder** (page header and empty state) opens the form
  with the time set to 09:00 tomorrow in the browser's timezone. The form has a **Repeat** switch, so a one-off can
  become repeating and the other way round. Finished reminders (sent, missed, failed) in History have **Reschedule**,
  which opens the same form. A repeating upcoming reminder has **Pause** / **Resume** and **Skip next occurrence**; a
  paused one shows a Paused tag. The Overview summary uses the same row, read-only. Refusals from pause, resume and
  skip appear on the page; refusals from a form appear in the form.

- **2.9 (2026-10-11)** — Reminders page. A seventh destination, **Reminders** (`/reminders`), between Automations and
  Models, lists what the assistant has been asked to remind the user of and lets them edit or delete it (SPEC-011).
  *Upcoming* rows show the time in the reminder's own timezone, the channel and, for a repeating reminder, how often
  and until when; an inline form edits the message, the time (or, for a repeating one, the repeat and its end date)
  and the channel, and shows the server's reason when it refuses. *History* lists sent, missed and failed reminders,
  each deletable. Deleting asks first. Reminders are created by asking the assistant, not on this page. The Overview
  Reminders panel links here.

- **2.8 (2026-10-11)** — Automations from playbooks, next run, test run. Each playbook in a workspace's Playbooks
  section has **Create automation**: it opens `/automations/new?workspace=<ws>&playbook=<id>`, where the form opens
  with that workspace chosen, **New task** selected, the playbook's text filled and the automation named after the
  playbook (all editable). The automation list gains a **Next run** column and the detail page a **Next run** row
  (`<time> (server time)`), from `next_run_at` (SPEC-007 §II.1). After a successful create the new automation opens
  and a prompt offers **Run now** to run it once (the same run a schedule would start) or **Not now**. The form's
  Create button is held back while the server says the chosen schedule is not valid. A playbook card shows **Append**
  only when a file is open to append to.
- **2.7 (2026-10-11)** — Writing an automation's task in the form. When creating, the form's Basics panel offers
  **Existing file** or **New task**. A new task is a text box, optionally started from a playbook (the library's
  playbooks, grouped by category; picking one fills the box and asks before replacing text the user wrote), saved
  as `<automation name>.md` in the workspace when the automation is created. An existing file of that name is
  replaced only after asking (identical text is left alone); declining or a failed write creates nothing. Before
  anything is written the form refuses a name already used in that workspace, and a name whose file is another
  automation's task (shown on the Name field), so a failed create cannot leave another automation running new text. Editing an
  automation keeps the file picker. The playbook library and the form share one "write a file, ask before replacing"
  rule (`useWorkspaceFileWriter`).
- **2.6 (2026-10-11)** — Automation schedule picker. The automation form's Schedule panel is one **Runs** choice
  (Manual only · Every few minutes or hours · Every day · Every weekday · Certain days of the week · Once a month ·
  Custom (cron)) with a time, weekday chips or day-of-month where they apply, so nobody has to write cron. It
  reads the schedule back in plain English and lists the next three runs in the server's time zone (stated on the
  panel), from `POST /admin/api/dispatcher/schedule/preview`. A schedule with no preset (a hand-written cron, a
  `30s` interval) stays under Custom, untouched. A new automation starts as Manual. The list and review use the
  same wording ("Every weekday at 07:00").
- **2.5 (2026-10-05)** — Saving from chats (SPEC-004 §II.8). A turn that saved an explicit "remember …" shows
  **Saved to memory** under its answer (from the turn's run record, so it survives a reload). The assistant header gains
  **Review for memories** (enabled for a saved, idle conversation): a drawer lists the model's proposed facts with where
  each applies and how it is recalled, already-saved ones disabled, and saves only the ticked ones.
- **2.4 (2026-10-04)** — Heartbeat and memory controls. Workspaces gain a **Heartbeat** section
  (`/workspaces/:ws/heartbeat`); the automation form's Heartbeat preset panel is gone. Memory defaults
  live in Settings → Local Engine and are overridden per automation (form) and per workspace
  assistant (Memory section) through one `InheritField` (Default (on|off) / On / Off). **New file** from a
  playbook asks before replacing an existing file. Markdown tables in model output scroll inside their own
  box instead of widening the page.

- **2.3 (2026-10-01)** — Navigation shortcuts and bulk file delete. The
  sidebar's Workspaces row gains an assistant shortcut (a hover-revealed chat
  icon) that opens the assistant of the last-opened workspace; it is not a
  seventh destination.
  Finished runs are links: the Activity drawer is addressed by `?run=<id>`,
  Overview's recent runs open it, and the run's automation and workspace link
  to their pages. The file tree deletes folders (with their content), a
  selection, or every file (`DELETE …/files/{path}?recursive=true`). The
  assistant message box grows with its text and can be expanded for a long
  paste. Assistant and automation output reads as a document (unboxed answer
  in a reading column) with a one-line activity summary that opens a step
  timeline; agent-internal control messages never show as the operator's.
- **2.2 (2026-09-30)** — The top strip carries host stats again (CPU, memory,
  GPU core, token throughput), on every destination, expandable to the detail
  card. The redesign had moved them to the Overview only, so they were missing
  on the assistant and automations pages. The metrics poll is now app-wide
  (owned by the strip) and pauses on a hidden tab.
- **2.1 (2026-09-30)** — Added the `retro-dark-soft` preset (faded black,
  canvas `#22201d`) and made it the default for first visits and for a dark
  OS; `retro-dark` (the original near-black ink) stays selectable and is
  still the cascade base in `tokens.css`. Behaviour change only for browsers
  with no stored theme choice.
- **2.0 (2026-09-30)** — Rewritten to match the shipped admin UI after the
  retro redesign (`docs/PLANS/ARCHIVE/cross-cutting/frontend-redesign-retro.md`).
  v1.0 described a single "Discovery Panel" (`DiscoveryPanel.vue`,
  `ModelGrid.vue`, `ToolManifest.vue`, `WorkspaceList.vue`) that never
  existed, a glassmorphic "Glass Deck" style with pulse animations, and a
  credential "Unlock" action. All three are withdrawn: the UI is a routed
  shell with six destinations, a token-based theme system with no
  shadows or glass, and masked-by-default secrets with no unlock step.
  The file keeps its name so existing references resolve.
- **1.0 (2026-05-30)** — Initial Discovery Panel spec.

## I. Intent

The admin UI (`frontend/`, served at `/admin`) is the single operator's
console for the proxy: it shows what the system is doing now, lets the
operator configure models, providers, guardrails and automations, and gives
each workspace a file explorer and an assistant. It runs on a LAN, has one
operator credential (a passphrase; no users or roles; scripts use named tokens),
and makes no network request outside the proxy's own origin.

## II. Functional Requirements

### 1. Shell and navigation
- Entries in a persistent, collapsible left sidebar: **Assistant, Overview, Workspace, Automations, Modules** (a group; Network
  is inside it), **Reminders, Models, Activity, Settings**. The group folds (remembered through `usePersistedState`), is open while
  a destination inside it is open, and a collapsed rail lists its destinations flat. The collapse state persists. Assistant and Workspace open the workspace last used
  (`/workspaces/<ws>/assistant`, `/workspaces/<ws>/files`), or the workspace list while none is known; the current entry
  comes from the route (an assistant route is Assistant, any other workspace route is Workspace). Run-end badges go to
  Assistant for an assistant run and otherwise to the owning destination.
- The app opens (`/`) on the assistant of the workspace last used, else the Overview; the brand links there. The last
  workspace is remembered through `usePersistedState`; one place (`useActiveWorkspace`, started from `App.vue`) keeps it
  valid: a workspace that no longer exists is forgotten, and when none is remembered the first is used.
- Below the desktop breakpoint the sidebar is replaced by a **bottom tab bar**: Assistant, Workspace, Automations,
  Reminders, and **More**, a sheet holding Overview, Models, Activity and Settings, and the **Modules** heading with Network under it. It respects the safe area
  (`viewport-fit=cover`); the content is padded clear of it, and the assistant fills the space between the top strip
  and the bar so its message box stays in reach. On a phone the Assistant page draws no top strip (its own bar names the
  chat and the workspace) and the tab bar steps aside while the message box has focus (2.78).
- A header carries the **workspace chip** (the workspace the shell opens; a menu switches it, keeping the section on a
  workspace page, and links to Manage workspaces; Settings, which is about everything, says "All workspaces"), the
  **host stats strip** (§II.8), a compact **Ask** field (wide screens only, 2.111), the run-activity pill (global lane state, §II.5) and the
  notification bell. On a wide screen a workspace page's section links sit in the same strip (2.111). A context drawer (Monitor) is available on every workspace section except the Assistant, whose run pill already lists the runs.
- The **Ask** field opens the assistant of the workspace last used as a column beside the page (a full-screen dialog on
  a phone). It resumes the conversation that is open, so a run started on the Assistant page carries on there; it is
  absent on the Assistant page, where the panel is never open, and while no workspace is known. Escape closes it. Only one
  `AssistantChat` is ever live (each owns a live connection): the panel and the Assistant page never coexist, and the
  Workspaces view closes its chat when it is left (the run continues on the server and replays when a chat opens).
- Every page is addressable by URL (§III.2); refreshing a deep link renders
  the same page. An unknown path renders a not-found page **inside the shell** — never a silent redirect.
- The first tab stop is a "Skip to content" link that moves focus to `main#content`.

### 2. Destinations
- **Overview** — health (active model, system metrics), running work with
  lane slot bars, recent runs.
- **Workspace** — the entry for the active workspace (the **Workspaces** list, with create and delete, is reached from
  the chip's "Manage workspaces"); per workspace: **Files** (tree + editor),
  **Assistant** (sessions with search, pins and time groups), **Memory**,
  **Playbooks**, **Heartbeat** (on/off, interval, model, alert connector, last check; warns when
  a check would wake the local model), **Settings** (the workspace guardrail layer, §II.6).
  The Memory section opens with the workspace's assistant-memory override, and Settings → General → Memory &
  reminders holds the two global hot-memory defaults. **New file** from a playbook asks before
  replacing a file that has different content (a missing or empty file is simply written).
- **Automations** — list without a workspace requirement, detail with run
  history, create/edit form, recordings.
- **Network** (under **Modules**) — the home network as a security view: Overview, Devices, Findings, Audits and Settings (see
  2.21, 2.24 and 2.25). It reads data the audit and the new-device check already keep; the one thing it adds that sends anything is the opt-in Nearby look (Constitution I.9).
- **Models** — everything about models, set up in one place (ADR-0090): the models as cards or a list with a side-panel editor, Providers
  (keys and provider settings), Engine (local llama.cpp, files on disk, model processes) and Routing. What is read about them is on
  Dashboard › LLM and host (see 2.77).
- **Activity** — the global run ledger; filters live in the query string so
  a filtered view is shareable, and so does the open run (`?run=<id>`), so
  any finished-run row elsewhere (Overview's recent runs) links straight to
  its details. A linked run no longer in the kept history says so. In the
  ledger and the run details, the automation and workspace names link to
  their pages.
- **Settings** — global configuration by section (`/settings/<section>`), under four tabs: **General** (Agents, Memory, reminders & attention,
  Storage & logging, Stacks — each its own `/settings/<section>` page; the first three over one form, `/settings/agents` is the first; Stacks is the list that switches a stack back on, 2.81), **Safety** (Sandboxing, Sign-in &
  access, Limits & reset — the two halves of the security form, which stays one draft and one Save — and Agent Guardrails), **Connectors**
  (Communication, Search — SPEC-008) and **Appearance**. A tab opens its first section; a tab with several shows them as a second row.
  On a phone `/settings` is the list of sections and each section is its own page with a way back (2.123). Nothing about models is in
  Settings (2.77).

### 3. Workspace file tree
- Fed by `GET /admin/api/dispatcher/workspaces/{workspace}/tree`
  (`docs/api-reference.md`): slash paths, sorted, breadth-first, **capped at
  5,000 entries** (`truncated: true` beyond); dotfiles and symlinks that
  escape the workspace are omitted; dependency directories are listed
  `collapsed` and not descended.
- All workspace file I/O is contained by `os.Root`, so a symlink cannot
  reach outside the workspace.
- The open file's path is part of the URL. Filtering shows at most **200
  matches** with a "showing N of M" status, so a filter over the full cap
  never blocks the main thread.
- Deleting is always confirmed. A file or a folder can be deleted from its row,
  and a folder is deleted with everything inside it. **Select** mode adds a
  checkbox to each row so several files and folders can be deleted together,
  and offers **Delete all files**. That removes every listed top-level entry,
  whatever the filter shows. Dotfiles are not listed, so they are kept.
  Deletes go through `DELETE …/files/{path}?recursive=true`, and the
  workspace root itself is refused. Deleting a folder that holds the open
  file closes the file.

### 4. Run notifications
- The bell also lists reminders that fired or failed (SPEC-011 §Changelog 1.6; Changelog 2.12 here) and Network alerts
  (Changelog 2.22); the rules below are for runs.
- Only **terminal** transitions notify: a run ending or an automation
  failing. Starting a run updates the pill, not the bell.
- The lane snapshot cannot tell success from failure, so an assistant run is
  reported as **ended**. Automation failure comes from the activity ledger's
  `error`, read only after an observed transition (coalesced per tick; one
  retry on the next tick if the entry is not there yet), never per tick.
- Correctness rules: dedupe by lane key **plus** run identity; the baseline
  is the first successful tick (runs finished before load never notify);
  failed ticks are ignored (never read as "every run vanished"); several
  endings in one tick coalesce into one summary.
- No new timers: detection rides the existing global activity poll, which
  pauses while the tab is hidden and ticks immediately on return. The tray
  keeps at most 20 notifications and remembers at most 200 seen runs. While
  unread notifications exist, `document.title` is prefixed with the count.

### 5. Run activity
- One global poller reads `GET /admin/api/active-runs` (lane holders, queue,
  and per-lane `limit` / `running` / `waiting` for slot bars; SPEC-007). A
  failed poll is surfaced ("run state unavailable"), never shown as stale
  live counts.

### 6. Settings and guardrails
- One save model per page: edits are a draft, **Save** / **Discard** act on
  the whole section, and one unsaved-change guard covers route leaves and
  tab close.
- A workspace's guardrails are a **layer** over the global configuration,
  merged exactly as the backend's `MergeWith` does (lists union, switches
  only turn on, numbers > 0 replace); the UI shows each effective value's
  source. A shared fixture keeps the TypeScript mirror and the Go merge in
  step (SPEC-006).
- **Network scan** (the Network page, and an automation whose agent is `security-auditor`; the page's Settings tab holds what was Settings → Network scan): every screen has a
  **Simple** view (default; plain sentences, one decision at a time) and an **Advanced** view (ports, versions, the full
  list, ranges, the unconfined switch), switched in the page header, remembered per person and shared by all of them, over
  the same data. A **Help** button on each screen opens one side panel; a warning's "Learn more" opens the right part.
  The scope saves on every action (no Save bar); the readiness banner names each missing step and its one fix.
  Accepting a finding ("This is fine") asks how long (30 days, 90 days, 1 year) and takes an optional note.
  What an audit scans (how thoroughly, whether the safe checks run, and under Advanced the networks and ports) is set in the form's "What the audit scans" panel and shown as one line on the audit's page; the server applies it, not the agent. Creating an audit is the ordinary new-automation form started from the **Network audit** playbook (the playbook library lists
  what each playbook sets up); the form and the automation page show what the computer is missing and whether the
  automation's network access cuts the scan tool off, and a failed audit run is explained in plain words with the fix, the
  original message behind "Show details". Network → Audits lists the audits that already exist (name, status, schedule, last run, **Open**) instead of offering to set one up; **Add another audit** and the recent runs are Advanced-only. The report also shows the problems the audit's checks found (SMBv1, anonymous FTP, a VNC or Redis with no password, expired certificates and a few more): worst first in Simple, with a severity tag in Advanced, each acceptable like an open port. A device the scan ran out of time on is flagged with an **Allow more time** shortcut to the Advanced "Time allowed per device" setting, and the report reads itself again when a run finishes.

### 9. Sign-in
- Sign-in is compulsory. Until a passphrase exists the admin API answers only the sign-in routes and every page is the
  setup page. The passphrase is set once, on `/setup`, with a one-time code made on the server by
  `llm-proxy auth setup-code`; the UI never makes or shows that code, and the page tells the person which command to run.
- Once a passphrase exists, the router sends every visit without a session to `/login?next=…` and returns to `next`
  (an address inside the app only) after signing in. A 401 from any request does the same; an event stream that fails
  without a reason asks `/auth/status` instead of retrying for ever. The message box's draft is kept in memory per
  workspace across that trip and comes back with the chat.
- A request the server answers `reauth_required` opens the **confirm it's you** dialog, then repeats once the passphrase is
  right. These are the destructive actions (wipe, reset, sandbox switches, secrets, MCP servers, new tokens, a longer
  session, a deep check of a device) and a settings save that changes what the model server runs. A script token cannot confirm a passphrase.
- **Settings → Safety → Sign-in & access** holds: the **Exposure** card (where the server listens, sign-in, encryption,
  inference key, webhook secrets n of m, sandbox; each item that needs attention says what to do), the passphrase, how
  long a sign-in lasts, where you are signed in (sign out one, or everywhere), script tokens (shown once) and the
  recent sign-in log. Nothing there shows a secret except a new token, once.

### 7. Theming
- Built-in presets: `retro-dark-soft` (default; a faded black, easier on the eyes), `retro-dark` (the original
  near-black ink), `retro-dark-lifted`, `retro-midnight`, `retro-forest`, `retro-plum` (more dark themes, each with its
  own accent), `retro-paper` (light), `retro-paper-cool` and `retro-sand` (more light themes). With no stored choice the UI
  follows the system colour scheme: a dark OS gets the default, a light OS gets `retro-paper`. The picker is Settings ·
  Appearance. Adding a preset means a block in `styles/tokens.css`, the id in `PRESET_IDS` (`types/theme.ts`, the one
  TypeScript list), a label in `theme/presets.ts` and the scheme in `public/theme-boot.js` (plain ES5; the boot contract
  test holds it to the list); `frontend/scripts/check-contrast.cjs` reads the ids from `tokens.css`, so the new block is gated at
  once and every pair must pass. A test fails if `tokens.css` and `PRESET_IDS` disagree.
- **Accent**: over any built-in theme the operator can pick one of eight swatches or any colour (Settings · Appearance, stored through `usePersistedState`, applied as overrides of `--accent-brand` and `--focus-ring`). The colour is moved toward white (dark presets) or black (light ones) until it reads on every surface and the preset's label colour reads on it (`theme/accent.ts`), so no preset × accent pair can fail the contrast gate; a unit test proves every preset × swatch and awkward colours. Choosing one while following the OS pins the theme that is showing; a custom theme keeps its own colours and the picker is disabled.
- Custom themes: duplicate a preset or import JSON; both paths run one validator. Only known token names are accepted;
  each value must match its kind's grammar (opaque colour, length, duration). Fonts and easing are not editable. A
  contrast failure blocks saving until the operator acknowledges it; a grammar failure always rejects. Themes export to
  JSON (they are device-local and would otherwise be lost with browser data).

### 8. Host stats
- The header strip shows CPU load, memory %, GPU core % and tokens/s from
  `GET /admin/api/metrics` on every destination; the GPU figure is omitted
  when there is no GPU. Below `md` only throughput stays in the strip.
- Clicking it opens the detail panel (a popover from `sm`, a bottom sheet
  below): CPU and memory meters, the GPU's VRAM, core utilization and
  temperature (or "Not reported"), throughput with a since-page-load
  sparkline, and a link to the Overview. Escape or an outside press closes it.
- Load levels colour the number, never replace it: CPU and GPU core turn
  amber from 50% and red from 80%; memory from 75% and 90% (used memory
  includes the OS cache, so ~70% is normal). The figures are not announced as
  a live region.
- Cost: one request per poll interval (10 s; the server samples the GPU on
  its own 10 s timer and caches host stats for 2 s), and a few text nodes per
  poll — measured at ~33 ms of main-thread time over 41 s on the assistant page.
- **This service** (the panel's last section, folded behind Show details, v2.80): the service and the running model server, each with CPU, memory, GPU memory,
  threads, open files and uptime, and the Go runtime. It has its own endpoint, `GET /admin/api/metrics/footprint`, read only while
  the panel is open and the section expanded (once on expanding, then every 5 s; paused on a hidden tab; the server caches 2 s), so a closed panel or a folded section costs nothing
  and the strip's poll is unchanged. A figure the platform cannot give is "Not reported" or left out, never a zero.

## III. Technical Architecture

### 1. Layout (`frontend/src/`)
- `views/` — one component per destination (lazy route chunks).
- `components/layout/` — shell (sidebar, bottom tab bar, header, workspace chip, ask field and panel, context drawer, skip
  link);
  `components/common/` — shared primitives by domain (`buttons/`,
  `display/`, `feedback/`, `forms/`, `layout/`); `components/ui/` — dialogs
  and toasts; `components/AgentIde/` — workspace/automation feature
  components (historical path, kept); `components/settings/` — settings
  sections.
- `composables/` — module-level singletons by domain; `services/` —
  stateless API clients; `domain/` — pure logic (e.g. guardrail layers);
  `utils/format/` — every user-visible number and time; `theme/` — token
  registry, presets, validator, apply; `router/` — route table and typed
  builders; `types/` — the only place exported types live.
- App-wide lifecycle is wired once in `main.ts` (router, theme boot,
  `startRunNotifications(router)`).

### 2. Routes
History mode under Vite's `base` (`/admin/`). Route names are constants in
`types/routes.ts`; every navigation goes through the typed builders in
`router/routes.ts` (`toWorkspaceFile(ws, path)`, `toAutomation(id)`,
`toSettings(section)`, `toActivity(filters)`, …).

| Path | Name | Notes |
|---|---|---|
| `/` | — | redirect → the assistant of the workspace last used, else `/overview` |
| `/login`, `/setup` | `login`, `setup` | bare (no shell), public: the only routes open to someone not signed in |
| `/overview` | `overview` | |
| `/workspaces` | `workspaces` | list; keep-alive |
| `/workspaces/:ws` | `workspace` | redirect → files |
| `/workspaces/:ws/files/:path(.*)*` | `workspace-files` | nested path in the URL |
| `/workspaces/:ws/assistant/:conversationId?` | `workspace-assistant` | notification target; the Assistant entry |
| `/workspaces/:ws/:section(memory\|playbooks\|heartbeat\|settings)` | `workspace-section` | `/security` redirects to `settings` |
| `/automations` | `automations` | |
| `/automations/new` | `automation-new` | |
| `/automations/recordings` | `automation-recordings` | static segment ranks above `:id` |
| `/automations/:id` | `automation` | |
| `/automations/:id/edit` | `automation-edit` | |
| `/network/:tab(devices\|findings\|audits\|settings)?` | `network` | under Modules; no tab is the Overview |
| `/models` | `models` | |
| `/activity` | `activity` | query: `kind`, `status`, `workspace`, `q`, `from`, `to`; keep-alive |
| `/settings/:section?` | `settings` | `workspaceScope: 'all'` (the header chip says "All workspaces") |
| `/design` | `design` | **dev builds only** — living token/primitive reference |
| `/:pathMatch(.*)*` | `not-found` | in-shell |

Keep-alive is opt-in by route meta (Workspaces, Activity); there is no global
`<KeepAlive>`. The kept-alive Workspaces view closes its assistant chat when it is deactivated.

### 3. SPA fallback (backend)
`handlers/admin_ui.go` serves existing files from the embedded bundle as-is.
Any other `GET` under `/admin` is a client route and receives `index.html` —
except paths that can only be files (`/admin/api/*`, Vite's `assets/`, and
root-level files), which **404** so a stale bundle or bad API call fails
loudly instead of receiving HTML.

### 4. Theme token contract
- `theme/tokenRegistry.ts` is the one list of token names and kinds;
  `styles/tokens.css`, the validator, the Tailwind map and the theme editor
  derive from it.
- Colour tokens are stored as opaque `R G B` channel triples so Tailwind's
  opacity modifiers work (`rgb(var(--x) / <alpha-value>)`); users author hex,
  `rgb()` or `hsl()` and the validator normalises. Translucency is a usage
  decision, never a token property.
- A theme is applied to `<html>`: `data-theme` selects the preset block, the
  `dark` class tracks the scheme, and a custom theme's validated overrides
  are inline custom properties (`theme/apply.ts`).
- **Pre-paint boot:** `public/theme-boot.js` is a blocking same-origin script
  in `<head>` that applies the stored, already-validated theme before first
  paint (no flash, no CSP change). It re-checks each value against a cheap
  grammar and falls back to the default preset on any error. A contract test
  proves it produces the same `<html>` state as `apply.ts`.
- Browser persistence goes through `usePersistedState` only (namespaced,
  versioned keys; corrupt data falls back): theme selection and custom
  themes, sidebar collapse, pinned sessions.

### 5. Data orchestration
- Polling goes through `usePolling`: it pauses when a keep-alive view is
  deactivated and stops on unmount. `useMetrics` counts its consumers and
  stops at zero; the header strip is a permanent consumer, so the poll runs
  for the app's lifetime and pauses while the tab is hidden (refreshing at
  once on return). `useGlobalRunActivity` runs app-wide (notifications depend
  on it) and pauses while the tab is hidden.
- Assistant runs stream over SSE (SPEC-001 events); the assistant is one
  module-level singleton.

## IV. Design Language
- A warm ink canvas with a cream light preset; the brand accent (persimmon by default) is never a state colour; mint /
  cobalt / citrine / red carry success / info / running / error.
- **Tone, not lines.** Panels, the header, the sidebar and the chat are set apart by surface tone (raised on canvas); a
  hairline border stays only where it says "this is an input" (fields, the composer), under the title of a flush panel
  and on a drawer's edge. Corners are 6 px (`--radius-sm`) and 8 px (`--radius-md`).
- The accent appears on the primary button (its hard offset), the current-page marker, focus and the logo.
- **No shadows**, except the primary button's hard brand offset. No glass, no blur.
- Components use semantic token classes only; raw Tailwind palette classes fail `npm run lint`.
- Typography (Inter, JetBrains Mono) is self-hosted; motion durations are tokens. Mono micro-labels and numerals are
  the retro signature.

## V. Accessibility and Performance
- Every preset passes the contrast gate
  (`frontend/scripts/check-contrast.cjs`, run by `npm run lint`; WCAG 4.5:1 for text roles); the
  preset test fails `npm test` on a regression.
- On a touch screen the message box uses 16 px text (a smaller field makes the browser zoom) and send, stop and expand are
  44 px targets; the bottom bar clears the home indicator.
- Every control is keyboard reachable with a visible focus indicator;
  icon-only buttons carry a label; toasts are announced through a live
  region.
- `prefers-reduced-motion` zeroes motion tokens, stops fixed-duration
  animations, and makes scripted scrolling instant.
- Every data view has loading, empty and error states.
- Budgets (measured 2026-09-30, see the plan's Phase 6): the tree at the
  5,000-entry cap renders collapsed in ~110 ms; filtering stays under ~70 ms
  with no long task at 1× CPU.

## VI. Security
- The UI respects `CONSTITUTION.md`; it talks only to its own origin.
- Model and user markdown is rendered only through
  `utils/markdown/renderMarkdown.ts`: raw HTML is escaped and only
  `http`, `https`, `mailto` and relative URLs become links. An image on another server is shown as a link (alt
  text and host), never loaded: an address can carry data out. The admin CSP limits images to
  `'self' data: blob:` as a second layer. Each table is wrapped in a
  horizontally scrollable box (`.md-table-scroll`, keyboard-focusable) so a wide table never widens
  the page; columns keep a readable width and long URLs wrap.
- Secrets (provider keys, bot tokens, connector webhook secrets) are write-only in the UI: shown masked, replaced,
  never read back in clear; a masked value sent back means "keep what is stored". The Copy button works on a plain-HTTP
  page (no clipboard API) through a selected hidden box, and says so when nothing can copy; a new token is then selected
  for the person to copy by hand.
- Guardrail approvals from the UI go through the same `GuardrailEngine`
  decision as agent calls (SPEC-006); one approval posts once.
