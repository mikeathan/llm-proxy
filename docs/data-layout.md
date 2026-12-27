# Data Layout

This document describes where the proxy stores its on-disk state, how the paths
are resolved, and how each artifact class can be cleaned up. It is the canonical
reference for "where are my sessions / runs / recordings".

## Root resolution

All files live under a single root directory. Resolution precedence
(highest → lowest):

1. `--data <dir>` — explicit flag, resolved against CWD.
2. `LLM_PROXY_HOME=<dir>` — environment variable.
3. `~/.config/llm-proxy` — default on macOS **and** Linux.

Source: `backend/internal/platform/paths/paths.go` (`Resolve`).

Two more environment variables name the front end for the admin pages (a tunnel or reverse proxy) without opening the UI by IP
address: `LLM_PROXY_ALLOWED_HOSTS` (names to add to `server.allowed_hosts`) and `LLM_PROXY_TRUSTED_PROXIES` (addresses or ranges
to add to `server.trusted_proxies`, e.g. `127.0.0.1,::1`: a proxy on this machine may connect over either). They are merged at startup and only add (`app.ApplyExposureEnv`,
`backend/internal/app/exposure_env.go`); `.env` files are read first, so they can be set there too.

The single root contains:

```
{root}/
├── settings.yml, registry.json (holds the weather service and place, the place rounded to 0.1°), secrets.json (holds the weather key as `weather:<service>` and the Hugging Face token as `modelhub:huggingface`), secrets.json.unreadable-<time> (a file that could not be read, kept when the owner chose Start again; ADR-0165), master.key(.hash) (the key itself is elsewhere when systemd holds it; ADR-0166), orchestrator.db, model-stats.json (calls per day and per model, 14 days; ADR-0085)
├── model-downloads.json  the model downloads: repository, commit, files, checksums, state (Models → Find models; a factory reset deletes the list, never the models)
├── model-tunes.json    the last tune of each local model and what was measured: arguments, speeds, memory (Models → edit a model; a factory reset deletes it)
├── vulnindex.json      the downloaded vulnerability data (network audit; Network → Settings; deletable there)
├── grants-moved.json   the one-time notice of the move from the two old folder lists to each workspace's granted_folders (shown on Workspace → Settings until the folders are saved; deletable)
├── decoys.json         who connected to a decoy service: source, port, count, times; no bytes (network audit; a factory reset deletes it)
├── identities.json     the SSH host key and TLS certificate fingerprints each service presented (network audit; fingerprints only; a factory reset deletes it)
├── places.json         the Places stack: start point, saved places, the row of quick searches (a factory reset deletes it)
├── places-map.db       the map kept by the Places stack: tiles and place entries looked at, up to the owner's limit, and saved areas (Places → Setup; not in a backup, a factory reset deletes it; ADR-0180)
├── devices.json        the devices seen on the network, by MAC address (network audit; names, approval, router MAC; a factory reset deletes it)
├── profiles/           the user's own prompt profiles, one *.md each (optional; see SPEC-012)
├── meta/               per-workspace metadata (sessions, state, config)
├── runs/               automation run dirs + LLM recordings
└── logs/               application logs
```

The playbook (task-template) library is not on disk: the shipped playbooks are embedded in the binary and read from there.
An older install may still have a `templates/` directory (and a `.shipped.json` in it); it is no longer read and can be deleted.

## What is stored (the data management page)

Settings → Storage & logging → What is stored lists every top-level entry of the data root as a row of its kind, with its size, and where it can
be removed; a stack's file is a row in the stack's group; an entry the service does not recognise is listed under its own name in the folded "Other files" group.
A database's `-wal`, `-shm` and `-journal` files count in its row. The workspace folders are shown as a size only, once. `GET /admin/api/system/storage` (`internal/app/datausage.go`, `internal/platform/datausage`). A new store
under the root must be added to `coreStoreKinds`, or it shows under "Other files".

## lab/ — experiments

- Path: `{root}/lab/{id}/`: `experiment.json` (title, pin, dates, model, purpose, and each version's request, state, model and tokens) and `v{n}.html` (the code of a finished version).
- Accessor: `backend/internal/platform/labstore/labstore.go`; rules: `backend/internal/core/lab/service.go` (ADR-0188).
- Kept until the owner deletes the experiment; each keeps its last 30 versions. Outside every workspace, so no agent reads it. *Clear runtime data* leaves it, *Factory reset* removes it.

## workspaces/ — agent working files

- Path: `{workspaces_dir}/{workspaceID}/` where `{workspaces_dir}` defaults to
  `{repoRoot}/workspaces` — the repo root is discovered by walking up from the
  current working directory to the nearest ancestor containing `backend/go.mod`.
  This anchors the default to the repo root regardless of which subdirectory the
  proxy is launched from (`go run main.go` from `backend/`, `frontend/`,
  `scripts/`, or the repo root all resolve to the same `{repoRoot}/workspaces/`).
- Accessor: `DataManager.WorkspacesDir()` (`backend/internal/platform/storage/manager.go`).
- Override: set `workspaces_dir` in `settings.yml` (absolute, or relative to the
  data root).
- When no repo root is discoverable (e.g. a packaged/systemd deployment launched
  from an unrelated cwd) and `workspaces_dir` is unset, the default falls back to
  `~/llm-proxy/workspaces` (or `{dataRoot}/workspaces`).
- These are the agent's **working files** — `AGENTS.md`, `heartbeat.md`, and any
  files the agent creates. They are kept **outside** the data root so they never
  sit beside `master.key`/`secrets.json`, and `wipeout`/`factory-reset`/
  `clear-runtime-data` never touch them.
- `reports/{automation}/{start time}-{run id}.md` — the final report of each finished automation run, written by the
  system (not the agent) so it outlives the 30-run history in `state.json` and the 30-day `runs/` reaper. Quiet heartbeats
  and runs with no reply write nothing. Nothing removes these files automatically.
- The per-workspace `meta/` (config, state, lock, process.log, heartbeat-status.json) and `sessions/`
  still live under `{root}/meta/{workspaceID}/`, separate from these files.

## meta/ — conversation sessions (assistant)

- Path: `{root}/meta/{workspaceID}/sessions/{sessionID}.json`
- Accessor: `PathResolver.SessionsDir` (`backend/internal/platform/storage/resolver.go`).
- These are the assistant **conversation transcripts** (user/model/tool turns).
  They are stored *outside* the workspace tree so the agent cannot read them via
  file tools — the separation is filesystem-based, not encryption.
- Cleanup:
  - Per-session: `DELETE /admin/api/conversation/sessions/{ws}/{session}`
  - All in workspace: `DELETE /admin/api/conversation/sessions/{ws}`
  - Both also remove the conversation's on-disk run dirs
    (`runs/{ws}/{model}/{sessionID}`) so deleting a chat does not orphan its
    events/recording artifacts.

## runs/ — automation runs and recordings

- Path: `{root}/runs/{workspaceID}/{model}/{task}/{timestamp}_{sessionID}/`
- Produced per automation execution when run logging is enabled
  (`--enable-runs` / `--record`), or via the recording client.
- A single run directory contains: `events.jsonl`, `run-meta.json`,
  `final-report.md`, and `recording.jsonl`: every request sent to the model and every reply, one JSON object per line
  (`type` is `request`, `chunk`, `response`, `done` or `error`; a request carries the whole conversation and the tools).
  It is written **whenever run logging is on** (Settings → Storage & logging), not only with `--record`: the model client
  is always wrapped in a recorder and each run's directory is handed to it. Credential-shaped values are masked before
  they are written (`tools.RedactForRecording`). `--record` is a separate process flag that also writes top-level
  recordings for replay tests and turns on the Recordings page; it is not needed to record a run.
- Reading a recording: `GET /admin/api/recordings` lists them (the store covers `runs/` even without `--record`);
  `GET /admin/api/recordings/content/{id}?type=request&last=1` returns the last request of a run as JSON lines
  (`?max_bytes=` bounds it, default 1 MiB; `X-Recording-Truncated` says when it cut anything). Strings are masked as they
  are served, so a recording written before masking existed is not readable raw through the API.
  `GET /admin/api/recordings/status` reports `enabled` (the `--record` flag) and `run_recordings` (listing available).
  `events.jsonl` keeps the newest snapshot of each reasoning / content stream (plus a checkpoint every
  10 s of a long stream), not every streamed chunk; nothing in the app reads it back.
- Cleanup surfaces:
  - **Per-recording** (removes the whole run dir when nested):
    `DELETE /admin/api/recordings/{id}` (UI: `RecordingsPanel.vue`).
  - **Per-run** (removes a single run by its history ID, plus its on-disk run
    directory and matching `state.json` history/last-run entry):
    `DELETE /admin/api/dispatcher/runs/{ws}/run/{run}` (UI: delete button on
    each card in `WorkspaceActivity.vue` and in the run detail views).
  - **Per-automation runs** (clears every run directory for an automation across
    all model subdirs and purges matching history, without deleting the
    automation itself): `DELETE /admin/api/dispatcher/runs/{ws}/{automation}`
    (UI: "Clear All Runs").
  - **Per-automation** (deletes the automation and its runs):
    `DELETE /admin/api/dispatcher/workspaces/{ws}/automations/{automation}`.
  - **Per-workspace** (removes `runs/{ws}` and sessions):
    `DELETE /admin/api/dispatcher/workspaces/{ws}`.
  - **Bulk** (wipes all runs + logs, keeps config/secrets/db):
    `clear-runtime-data` (UI: `SecuritySettings.vue`).
  - **Full uninstall** (removes the entire single root — config, secrets, DB,
    meta, runs, logs — *and* the workspaces directory, then stops the
    process): `POST /admin/api/system/wipeout` (UI: "Wipeout (Uninstall)" in
    `SecuritySettings.vue`). Guarded against active work and against wiping `/`,
    `$HOME`, or an ancestor of `$HOME`.

All deletion paths are guarded: the target must resolve beneath `runs/`, must
not be a symlink, and the run/automation endpoints reject invalid workspace IDs
and `.`/`..` path segments explicitly so `filepath.Join` can never collapse a
segment into a sibling directory.

## Reset & uninstall controls

Three admin endpoints govern destructive cleanup, in increasing severity. All
refuse to run while assistant/automation runs or live shell sessions are active.

| Control | Endpoint | Removes | Keeps | Process |
|---|---|---|---|---|
| Clear runtime data | `POST /admin/api/system/clear-runtime-data` | `runs/`, `logs/`, `meta/*/sessions`, `meta/*/process.log`, `meta/*/.lock` (dirs recreated) | settings, secrets, master key, `orchestrator.db`, `meta/` structure, `workspaces/` | stays running |
| Factory reset | `POST /admin/api/system/factory-reset` | resets `settings.yml`, `registry.json`, `secrets.json`, `master.key` to defaults (fresh key); deletes `lab/` and every `secrets.json.unreadable-*`; also deletes the downloaded `vulnindex.json` and the device list `devices.json`, `identities.json` and `decoys.json` (cleanups registered with `AppContext.AfterFactoryReset`; a failure is returned as `warnings`, never undoing the reset) | `orchestrator.db`, `meta/` (scan results, accepted findings, fix records), `runs/`, `logs/`, `workspaces/` | stays running |
| Wipeout (uninstall) | `POST /admin/api/system/wipeout` | the entire single root **and** the workspaces directory | nothing | stops (`os.Exit(0)`) |

`wipeout` is a separate operation rather than a composition of the other two:
neither clears `orchestrator.db`, the `meta/` structure, or
`workspaces/`, and neither stops the process. It additionally refuses to wipe
`/`, `$HOME`, or an ancestor of `$HOME` (`validateWipeTarget` in
`storage/reset.go`) so a misresolved `--data`/`workspaces_dir` cannot destroy the
host. All three are surfaced under "Reset Controls" in `SecuritySettings.vue`;
the wipeout button confirms through the shared `ConfirmDialog`.

## Why two locations?

`meta/` and `runs/` serve different purposes and are intentionally separate:

- **Lifecycle**: sessions persist forever (resume a chat); run dirs are
  ephemeral telemetry/replay output you may prune.
- **Security boundary**: sessions are hidden from the agent (outside the
  workspace); runs are operator-facing logs, not agent memory.
- **Consumers**: sessions feed the UI chat list; runs feed the automation
  dispatcher, SSE event stream, and the recording store.

There is no duplication of "the same thing": `meta/` is chat memory, `runs/` is
run telemetry.

## Startup logging

On startup the proxy logs its resolved layout (root, meta, runs, logs) at the
`data layout` info line in `boot.go`, both to stdout and to `logs/llm-proxy.log`.
