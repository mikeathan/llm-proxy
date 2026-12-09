---
status: partial
last_updated: 2026-11-28
specs: [SPEC-003, SPEC-013]
---

# Handoff: Storage redesign, Stacks in Settings, explanations behind an (i), and where weather lives

**Merged (checked 2026-12-09):** in #325 (`fe858c68`), with ADR-0092's weather service. The branch and "uncommitted" lines below are history. Item 1 is decided (ADR-0092 accepted and built); items 0, 2 and 3 are still open.

**Branch:** `storage-redesign-quiet-ui`, made from `origin/main` (32bbd3d2) on 2026-11-28. **Nothing is committed or pushed.** The rebuilt
`backend/internal/transport/http/frontend_dist/` belongs in the commit (the built `index.html` and the assets it names).

## Built (two pieces, both uncommitted on this branch, the weather on top of the quiet-UI work)
**Weather (ADR-0092, accepted on the owner's request, 2026-11-28):** `backend/internal/core/weather` (Geocoder and Forecaster split; Open-Meteo, WeatherAPI.com, Met Office; the service with a 30-minute cache and last-good-with-age), `app/weather.go` (the guarded opener over `NetworkTools`, which gained `OpenCredentialed`), the `registry.json` weather block and its save boundary (`models.WeatherConfig`), `GET /admin/api/weather/search`, `POST /admin/api/weather/test`, the Settings → Connectors → Weather screen (`WeatherSettings.vue`, `StoredKeyField.vue`), and the read-only `Weather` port in `stacks/sdk` with `core/stackport/weather.go`. Keys are the tool secret `weather:<service>`. Checked live without a key: Open-Meteo search and forecast; a bad key makes both keyed services answer 401, shown as "refused the key". **Not checked live: a good key on WeatherAPI or the Met Office (fixtures only; the Test button is the owner's check).** Left out on purpose: MET Norway and NWS (contact details in every User-Agent). Next: the Newsroom block (see the weather handoff), a dashboard card, an assistant tool, and folding `SearchSettings` into `StoredKeyField`.

**Quiet UI:**
- **Storage card** (`components/settings/StorageReportCard.vue`, `utils/storage/groups.ts`): groups (This service, one per stack, Your workspaces, Other files folded
  and muted), one line a row, where-to-remove behind an (i), the Newsroom's two clear buttons side by side. The old "Not described" yellow line is gone.
- **Storage report names** (`backend/internal/app/datausage.go`, `platform/datausage/datausage.go`): `-wal`/`-shm`/`-journal` join their database, the workspaces folder
  is shown once, and `dashboard.json`, `topics.json`, `netaudit-web-templates`, `.setup-paths` and the old playbook folder are named. A stack file's title is its file name.
- **Add a stack is gone:** no menu entry, no `/stacks` route, no `stacks` destination. **Settings → Stacks** (`components/settings/StacksSettings.vue`) is the one way back
  to a stack switched fully off.
- **`InfoTip`** (`components/common/display/InfoTip.vue`, replaces the unused `InfoTooltip`) and an `info` prop on `Panel` and `PageHeader`; used on Storage, Stacks and the Settings head.
- **Weather advice:** [ADR-0092](../../decisions/ADR-0092-weather-is-a-core-service-with-one-place-and-one-provider-that-the-newsroom-and-others-read.md), **proposed**, nothing wired.

## Checks run (2026-11-28)
See the final message for the exact commands and the last results. Visual: the first run on this branch (469 passed, 1 failed, `radio.visual` mobile "scan plan opens", a 30 s timeout)
**overlapped my first edits while the dev server was live-reloading**, so it is not a clean baseline; that spec passed in the next full run (474 passed), so it is a flake. That full run also
failed my own two mobile Storage and Stacks specs: their baselines had been written with `SCREENSHOTS=1`, whose full-page look-at changes what the comparison captures. The comparison now comes first,
the baselines were rewritten without the variable, and the spec passed three runs in a row (and again with the variable set).
**Twenty other visual specs fail now (all 8 `design.visual` themes at both widths, `models.visual` desktop "list with the editor" and three mobile ones), and they fail the same way on a pristine
`git archive HEAD` of this branch's base**, so it is the machine, not this change (they passed in two earlier runs today; the content is shifted sideways, the 11 px scrollbar gutter in
[the models learning](../../learnings/admin-ui.md)). One part is this change's, though: the `models-list-editor` desktop baseline draws the **Add a stack** menu entry, so it (and possibly the
`design` desktop ones) must be regenerated once the machine is steady. I did not update them: I cannot tell the drift from the change until they pass on a clean base. **Not run:** anything on vertex.

## Left, in order
0. **Make the visual run steady, then refresh the baselines that drew "Add a stack"** (above). Check `npm run test:visual` on the base first.
1. **The owner decides ADR-0092** (a core weather service, one place in Settings → Connectors, a port). It adds outbound hosts, so it needs the owner. Then build item 1 of the weather handoff.
2. **Apply the (i) to the pages with the most always-visible text.** `Panel` now draws an (i) in the body's top corner when it sits inside a dashboard card (the card draws the title; tested), so the pattern covers cards. What is left is the per-text review of each page. `StorageReportCard` is only in Settings (`GlobalSettings.vue`), so it is not affected. Measured as characters in `*_INTRO/_SUBTITLE/_NOTE/_HELP…` constants and `subtitle=` (long ones only; text written
   straight into a component's template is not counted): `constants/netaudit.ts` 62 strings, about 8,900 characters (the Network stack); `constants/radio.ts` 21, about 3,000;
   `constants/newsroom.ts` 23, about 2,300; then `mcp.ts`, `radioIdentity.ts`, `reminders.ts`. Do one page at a time with the owner looking at it: keep every problem, empty
   state and destructive-action question in the page.
3. **Look at it on vertex** with the real data folder. `.cache` is the one name no code in the repo writes (it may be another program's); it stays under Other files.

## Traps found
- The old report listed the workspaces folder twice (as an unknown file and as the people's row) when it sat in the data folder; the total counted it once, by accident.
- `InfoTip` opens on `pointerenter` only for `pointerType === "mouse"`: a touch fires an emulated hover before the click and would close it again.
- A grep with an unquoted `--include=*.vue` fails silently under zsh; quote the glob.
- `useDismissable` closes by writing `false` to the ref it watches, so `InfoTip` gives it a writable computed that clears both the hover and the pinned state.

**First file to open:** `frontend/src/components/settings/StorageReportCard.vue`.
