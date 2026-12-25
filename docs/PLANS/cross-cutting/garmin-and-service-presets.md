---
status: partial
date: 2026-12-15
last_reviewed: 2026-12-15
related_specs: [SPEC-008, SPEC-003]
constitution_references: [I.2, I.5, III.6, V.2]
related_plans: [sources-and-panels.md, services-and-panel-fixes.md, cloud-privacy-firewall.md, dashboard-cards-redesign.md]
evidence: Owner request 2026-12-15 ("find a place to fit some integration starting with Garmin ... view my selected stats in a panel ... not as a standalone thing but something that can be extended with more services"), then "start the work unattended ... plan accordingly for best architectural design and UI/UX design". Code read the same day - stacks/agents/sources (sources.go, chain.go, trust.go), templates.go, mcpclient/server.go, panels/panels.go, tools.go, services.go; ADR-0097, 0098, 0110, 0113, 0118. Garmin - developer.garmin.com Personal FAQ and overview; github.com/garmin/connect-personal-api-python (auth.py, client.py, constants.py), read through a fetch, not run.
---

# Garmin first: outside services as presets of an HTTP source

**Status:** partial. P1 to P4 were built on 2026-12-15 in the working tree of `main`. They are not committed, which waits on the owner's
approval. The owner's first real Test of Garmin (P0) and the key-expiry notice (P5) are left.
- Decision record: [ADR-0146](../../decisions/ADR-0146-an-outside-service-is-a-preset-of-an-http-source-with-a-key-exchange-sign-in-and-date-places.md).
- Contract: SPEC-008 2.20.
- Design mock of the Garmin cards: [garmin-and-service-presets-mocks/index.html](garmin-and-service-presets-mocks/index.html).

## Where it fits (answer to "a stack, or something else?")

It fits the **HTTP source** in the Agents stack, not a new stack.

A source already does most of the work:
- a service with named reads (ADR-0098);
- a sealed key and the guarded client, with an https pin when one is set;
- units on its values (ADR-0109);
- panels, panel templates (ADR-0113) and a card's last good reading.

One stack per device was already turned down (ADR-0097). What Garmin needed is small and generic, and each piece serves every later service:

```
 Known services (repo data)          Owner's sources (settings, sealed key)        Dashboard
 ┌──────────────────────────┐ copy  ┌──────────────────────────────────────┐ read ┌────────────────┐
 │ garmin: base, exchange,  │──────▶│ garmin  base=personal.connectapi...  │◀─────│ Panel "today"   │
 │  reads w/ {date:*},      │ (form)│  auth=exchange(key sealed)            │      │  steps, RHR,    │
 │  every 15 min, panels    │       │  reads: today, sleep, hrv, week...    │      │  body battery   │
 │  only, help + key link   │       │  every=900 panels_only=true           │      └────────────────┘
 │ (next: oura, intervals…) │       └───────────────┬──────────────────────┘
 └──────────────────────────┘                       │ Reader: token in memory, date places, floor,
                                                    ▼ guarded client, 1 MiB, 15 s, last good reading
                                          personal.connectapi.garmin.com
```

| Piece | Built | Where |
|---|---|---|
| **Key for a token** (`exchange`) | The sealed key goes once to a token path on the same host (`Authorization: <scheme> <key>`, POST). The token lives in memory only, is traded again when under 1 h is left or after a 401 (once), and only one trade per source runs at a time. A token cut under a day sets `key_ends_soon`. Sources only; the model cannot draft it. | `mcpclient/server.go`, `sources/exchange.go` |
| **Date places** | `{date:today}`, `{date:yesterday}`, `{date:month_start}`, `{date:-N}` (N from 1 to 31), filled as local `YYYY-MM-DD`. A new day reads afresh. | `sources/dates.go` |
| **Floor and chat switch** | `every` is the least time between requests for one read. With `panels_only`, the source reaches no model: no chat tool, a refused chat call, `propose_panel` refuses a piece of it before any dry run, `check_setup` names its pieces without values, and the capability panel shows no reads or panel step. Panels and Test still read it. | `sources/sources.go`, `tools.go`, `services.go` |
| **Known services** | `GET /sources` answers `presets`. A new, blank form shows a gallery. Picking one fills the form and shows where to make the key. Garmin is first. | `presets.go`, `SourcePresets.vue`, `SourceDetail.vue` |
| **A panel of picked values** | For each read with picked values that no usual panel covers: "Add a panel: garmin today", with one number per value, refreshed no faster than the source. This is how a panels-only source reaches the dashboard without a chat. | `templates.go` `offersFor` |

### UX flow (built)
1. In Agents, Tools, HTTP sources, the owner presses **Add a source** and sees **Start from a known service**, with a Garmin Connect tile.
   **Use Garmin Connect** fills the name, address, the "Key for a token" sign-in, nine reads, "Ask it at most every 15 minutes", and the
   chat switch off.
2. A callout says where to make the key, with a **Make a key ↗** link to Garmin's own page, and what reaches where (panels only, token in
   memory).
3. The owner pastes the key, tests `today`, clicks the values wanted (steps, resting HR, …) and saves with the passphrase.
4. The source then offers **Add a panel: garmin today**, and the card goes on Home. Sections and columns place it (ADR-0144). Since ADR-0147
   (2026-12-16) that offer is under *Ready to add* on the Panels page, and **New panel** builds a Garmin panel without picking values on the
   source first: Panels → New panel → garmin → today → Read it → click the values → Save.

### When a stack *would* be right (G6)
A new stack is justified only if a service needs one of these:
- its own **history** (more days than the API returns);
- **background sync**;
- **push** delivery to a public endpoint;
- an **OAuth redirect** sign-in.

Garmin Personal needs none of them. A later "Health" stack could keep Garmin, Oura and Withings history together and read from sources
through a port. Decide that when a card first needs more history than a read can return.

## Garmin facts used (read 2026-12-15, not yet tried against the owner's account)

**Getting a token**
- The key is made at `connect.garmin.com/app/settings/personalApiToken` and lasts 30, 90 or 180 days or a year. It is shown once.
  No approval step is needed. Garmin's pages give no price; DC Rainmaker says the first two tiers are free.
- Exchange: `POST https://personal.connectapi.garmin.com/personalapitoken-service/personal-api/personal-api-key/token` with
  `Authorization: ApiKey <key>`, no body. The answer is a bare JWT that lasts 24 h, or until the key ends if that comes first.
  There is no refresh token.

**Reading**
- Reads are GETs with `Authorization: Bearer <jwt>`. Pull only.
- The preset's reads (Garmin's paths):

| Read | Garmin path |
|---|---|
| `today`, `week` | `/usersummary-service/v2/dailysummaries?startDate=…&endDate=…` |
| `sleep` | `/sleep-service/sleep/dailySleep?date=…` |
| `sleep-week` | `/sleep-service/sleep/dailySleepSummariesByDate?…` |
| `hrv` | `/hrv-service/hrv/daily/{start}/{end}` |
| `body-battery` | `/wellness-service/wellness/bodyBattery/reports/daily?…` |
| `stress-week` | `/usersummary-service/stats/stress/daily/{start}/{end}` |
| `vo2max` | `/metrics-service/metrics/maxmet/daily/{start}/{end}` |
| `activities` | `/activitylist-service/activities/search/activities?start=0&limit=10` |

**Not known yet**
- **Field names.** The Swagger page draws in the browser and was not read.
- **Limits.** No rate limits, longest range or backfill are stated.
- **Training readiness.** It may not be offered; one commenter says so, unverified.
- **Garmin's terms on AI use.** A commenter quotes a clause against "AI generated knowledge" from device data; unverified. Read
  https://www.garmin.com/en-US/legal/terms-of-use/ before switching the chat on for Garmin.

## Owner decisions

The owner asked for the work to be started unattended with the best design, so each decision below was taken as recommended. The owner can
reverse any of them.

| # | Question | Taken |
|---|---|---|
| G1 | General pieces or a Garmin-only reader? | General (a key-for-a-token sign-in, date places, floor and switch, presets). The next service is data only. |
| G2 | Whose time zone fills `{date:today}`? | The service's local zone (`time.Local`; on vertex, the systemd unit's). A per-owner zone setting is left until a need is seen. |
| G3 | Can the assistant read Garmin in chat? | Off by default (`panels_only`). The owner can switch it on per source; the switch's details say the data then goes to the chat's model. |
| G4 | Floor between Garmin reads | 15 minutes (`every` 900). |
| G5 | Key expiry warning | Built: the source's screen says when the service cut the token's own life (exp − iat, else from arrival) under 23 h (`key_ends_soon`). Left: a notice before expiry, and the same line on the card (P5). |
| G6 | A history store (Health stack) now? | No. |
| G7 | Which stats go on the first panel? | The owner picks them in Test. Proposed curated panels are in the mock; they ship as usual panels once P0 shows the field names. |

## Phases

**P0: see the real answers (owner, about 10 minutes, on vertex).** Not done.
1. Check that Garmin answers the exchange as the reader sends it. The reader's request differs from Garmin's Python example: it sends
   `Accept: application/json, text/plain;q=0.8, */*;q=0.5` and `Content-Type: application/json` with an empty body. Run, with the key
   kept out of the shell history:
   ```
   read -s K
   curl -sS -X POST -H @<(printf 'Authorization: ApiKey %s' "$K") -H 'Accept: application/json, text/plain;q=0.8, */*;q=0.5' -H 'Content-Type: application/json' https://personal.connectapi.garmin.com/personalapitoken-service/personal-api/personal-api-key/token | cut -c1-20
   ```
   Expect the start of a JWT (`eyJ…`). A 4xx here means the reader's headers must change.
2. Add Garmin from the gallery, paste a 30-day key, then Test `today`, `sleep` and `hrv`.
3. Click the values wanted and save.
4. Paste the top-level key names of each answer (not the values) into this plan.

*Accept:* field names recorded for `today`, `sleep` and `hrv`, and the answer sizes noted. A week of `dailySleep` may come near 1 MiB.

**P1: key-for-a-token sign-in.** Built.
- Tests in `sources/exchange_test.go`: one trade serves many reads; a near-end token is renewed; a 401 trades again once; a refused key is
  a fixed phrase without the key or the address; a short token means the key ends soon; token-answer shapes; validation; an MCP server
  refuses the kind.
- Tests in `presets_test.go`: a draft cannot carry it.

**P2: date places.** Built. Tests in `sources/dates_test.go`: the edges at 23:59 and 00:01, the daylight-saving change on 29 March, `-31`
across February, refusals, labels, and a new day read afresh.

**P3: known services.** Built.
- Tests in `presets_test.go`: every preset validates, carries evidence and no key, and picks no values; the list answers `presets`.
- Frontend: `sources.test.ts` and `SourceDetail.component.test.ts` cover the gallery, the fill, the help link, the exchange fields and the
  date hint. The visual spec "a new source starts from a known service and fills in Garmin" covers desktop and phone.

**P4: floor, chat switch and panel of picked values.** Built.
- Tests: `TestRead_ASourceFloorKeepsTheReading`, `TestSources_PanelsOnlyStaysOffTheChat` and `TestOffers_APanelOfEachReadsPickedValues`.
- The usual Garmin panels wait on P0.

**P5: key expiry notice.** Not built.
- Let the owner type the key's end date, or use `key_ends_soon`.
- Send a notice through the Agents stack's notice port (ADR-0072) 7 days before the end and on the day.

*Accept:* a fake clock at 8, 7, 1 and 0 days.

## Checks run (2026-12-15)

Passed:
- `cd stacks/agents && go test -race ./...`
- `cd backend && go build ./... && go test ./...`
- `go run ./tools/check-complexity/`: no new violations.
- `cd frontend && npm test`: 503 files, 4631 tests.
- `npm run build`
- `npx playwright test`: 656 passed, 44 skipped.
- `./scripts/check-agent-harness.sh`

**Not run:** any call to Garmin. The exchange and the reads were tested against a fake server only. Garmin's terms of use were not read.

**Next time, start with:** `git status`, then P0 step 1 on vertex after deploying.

## Risks and traps
- **Unofficial Garmin libraries** (`garminconnect`, `garth`, community MCP servers) sign in with the owner's password. Do not use them.
- **A token in a log.** The exchange answer is the token. The exchange keeps no body in any error, and the test checks the error text.
- **The 1 MiB cap.** A week of `dailySleep` may come near it. If a read is too large, shorten its range (`{date:-2}`).
- **The answer's fields in the composable.** `useHttpSources` copies only the answer fields it knows (see `learnings/mcp.md`, 2026-12-15).

## Remaining Work
1. Owner: review the uncommitted change and approve a branch, commit and PR. Then deploy and run P0 on vertex.
   - 2026-12-16: the first save on vertex dropped the exchange sign-in, floor and panels-only (core's `models/agents_config.go` lacked them; fixed, not yet merged). After that fix deploys, re-save the Garmin source and run P0 again.
2. Curated Garmin panels ("Today", "This week", "Last activity") as usual panels in `templates.go`, from the P0 field names (see the mock).
3. P5, the key expiry notice.
4. More presets, each after a real Test (candidates: Oura personal token, Intervals.icu). OAuth-redirect services need their own ADR.
   - 2026-12-16, Blueair purifier (owner's 311i Max / 3350i): **owner to decide**. It is not a preset: the cloud is unofficial, the sign-in is the app's
     email and password in three steps on two hosts, and `user_id` comes from a token claim (facts and gaps: `docs/learnings/mcp.md`, 2026-12-16).
     Options: (a) no code — Home Assistant with `ha_blueair`, then a bearer source on HA's `/api/states/<entity>`; (b) declared sign-in steps,
     now proposed as ADR-0149 and plan [cloud-service-sign-in.md](cloud-service-sign-in.md) (the owner chose to plan this on 2026-12-16).
5. After merge and use, harvest: mark ADR-0146 accepted, record the as-built UX in SPEC-003, and archive this plan.
