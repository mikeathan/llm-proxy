---
status: active
date: 2026-12-16
last_reviewed: 2026-12-16
related_specs: [SPEC-008, SPEC-003]
constitution_references: [I.2, I.5, II.3]
related_plans: [garmin-and-service-presets.md, http-sources-from-the-network.md]
evidence: Owner, 2026-12-16 - "my air filter is blue air pure 311i max (3350i) how can i add it to sources", then "its more the ability to add a cloudbased device in the service ... a generic solution", then "yes" to a decision record and plan, asking where it fits, what it is called, how other services join and how the cloud sign-in works. Research - docs/learnings/mcp.md (2026-12-16, two entries); code read - stacks/agents/presets.go, stacks/agents/sources/exchange.go, stacks/agents/pick/pick.go, models/agents_config.go.
---

# Cloud services: sign-in steps, list items by name and epoch places (Blueair first)

**Status:** active. S1 to S5 are built on branch `cloud-sign-in-and-dashboard-layouts` (2026-12-16, commits 4a5ced6c to 7439f78b, not pushed); S6, the owner's real Blueair Test, is next. Handoff: [cloud-service-sign-in-handoff-2026-12-16.md](cloud-service-sign-in-handoff-2026-12-16.md).
- Decision record: [ADR-0149](../../decisions/ADR-0149-a-cloud-service-signs-in-with-declared-steps-and-reads-pick-list-items-by-name.md).
- Builds on [garmin-and-service-presets.md](garmin-and-service-presets.md): presets, the `exchange` sign-in, date places, floor, panels-only.

## Where it fits
- **Stack and module:** the Agents stack, Sources module (`stacks/agents/sources/`), the same place as Garmin. No new stack and no new module.
- **On screen:** "HTTP sources" becomes **Sources**. The new-source chooser has three groups: *Found on your network*, *Cloud services*
  (presets) and *Your own address*.
- **In code and storage:** the names stay (`sources`, `source__<name>`, `agents.sources` in the config), so nothing is migrated.
- **New code:**
  - `sources/steps.go`: the sign-in engine, beside `exchange.go`;
  - `[key=value]` in `pick/pick.go`;
  - epoch and `auth:` places beside `sources/dates.go`;
  - a `Steps` block, the plain `Values` and their choices in the source's auth, stored with the source (`models/agents_config.go` and the
    stack's copy; trap: core's `agents_config.go` dropped Garmin's new fields once, see garmin plan Remaining Work 1);
  - the Blueair entry in `presets.go`, which only fills the form in.
- **Nothing is hard-coded.** The code runs steps and knows no vendor. Every address (the base address, each step) and every plain value lives
  in the owner's source and can be edited in the form. A preset is a starting point; the owner can also write steps for a service no preset
  knows.

## How the cloud sign-in works (Blueair as the example)
1. The owner picks *Cloud services → Blueair*, which fills the form in. The owner types the account email and password (sealed with the
   passphrase on Save, as one value) and picks the region from the preset's list (a plain value: US, EU, AU, CN). The form says "Your password
   is sent to accounts.eu1.gigya.com". The steps are folded below, for reading or changing.
2. On the first read, the engine runs the source's steps through the guarded client. It keeps the results in memory:
   - **login:** `POST accounts.{value:region}.gigya.com/accounts.login`, a form of `{value:gigya_key}`, `{secret:email}`, `{secret:password}` and
     `targetEnv=mobile`, keeps `sessionInfo.sessionToken` and `sessionInfo.sessionSecret`;
   - **jwt:** `POST …/accounts.getJWT` with those two, keeps `id_token`;
   - **token:** `POST <api-host>/prod/c/login` with the headers `idtoken` and `Authorization: Bearer {step:id_token}`, keeps `access_token`;
     the sign-in value `user_id` is the `username` claim of that token.
3. Every read sends `Authorization: Bearer {step:access_token}`. Before the token's `exp`, or after one 401, the steps run again. One sign-in
   per source runs at a time, and nothing is written to disk.
4. Reads:
   - `devices`: `GET /c/registered-devices`;
   - `state`: `POST /c/{auth:user_id}/r/initial`, chained from `devices` for the uuid, fields such as `deviceInfo[0].states[n=fanspeed].v`;
   - `air`: `GET /c/{auth:user_id}/r/telemetry/5m/historical?did={uuid}&from={epoch:-1h}&to={epoch:now}&s=…`.
5. Panels show what the owner picked after a real Test. The floor is 300 s, and panels-only is on by default.

## How other services join
- **A key or token service:** a preset with the existing sign-ins.
- **A single key trade:** `exchange`.
- **An app login:** `steps`.

The owner can add any of these in the form with no release: choose the sign-in kind, write the steps if it is an app login, and Test. A preset
is the same thing written once in `presets.go` (title, how to get the values, addresses, steps, reads, floor, evidence) so it starts filled in.
A preset needs a real Test before fields or panel templates are added. OAuth (Netatmo, Ecobee) and request signing (SwitchBot, Tuya) are later ADRs. A vendor with a community MCP
server can already be added as an MCP server.

## Owner decisions (S0, made 2026-12-16)
The owner asked for a generic way, not Blueair logic in the code ("i was hoping for generic one"), and agreed to owner-written steps with
presets as pre-filled forms. To the open questions the owner answered "yes ... that reflect the new decisions":
1. **ADR-0149 approved**, as rewritten for owner-written steps, including unofficial app logins in presets and the account password stored
   sealed.
2. **On screen the module is "Sources".**
3. **Public client keys ship in presets** as plain values. The plan's reading of "yes" between the two options offered is a narrow gitleaks
   allow entry for `presets.go`, made in S5; the owner can still choose "paste it once" instead. Changing the hook config is a CI change, so
   show it in the PR.
4. **Blueair region: EU** (assumed; confirm at the first real Test, S6).

## Phases
- **S1. `[key=value]` in `pick`:** parse, match the first item, refuse nested or empty selectors; tests in `pick_test.go`. The panel builder's
  read explorer offers it when an item has an `n`, `name` or `id` key (frontend `answerExplorer`).
- **S2. Epoch and `auth:` places:** the closed set, `safeValue`, label prefixes refused; tests beside `dates_test.go`.
- **S3. The `steps` engine:**
  - validation of the owner's steps (address rules, closed places, at most 4 steps and 8 results; no secret in a read's path, body or query);
  - multi-value sealing;
  - in-memory tokens, renewal, single flight, the 401 retry, rate-limit hold-off;
  - fixed phrases and error-code mapping.

  Tests against an `httptest` Gigya and API (wrong password, pending registration, 229, an expired token, a 401 after expiry). Check
  `go run ./tools/check-complexity/`.
- **S4. Form and chooser:**
  - the "Sources" rename and the *Cloud services* group;
  - a **Sign-in steps** kind with a step editor: method, address, body, headers, results, error phrases;
  - the source's secret fields (masked, never returned) and plain values with a preset's choices;
  - "Your password is sent to <hosts>";
  - a changed host, or a secret moved to another step, clears the secrets and asks for them again;
  - Test step by step (status and which results were found, never a secret or a token).

  Component and visual tests, and a backend test that a saved source cannot keep its secrets after a step's host changes.
- **S5. Blueair preset:** reads with no fields; evidence line; floor 300; panels-only.
- **S6. The owner's real Test** on vertex (311i Max): pick values, then curated panels from the real answer (pm2_5, fan speed, filter use,
  standby).
- **S7. Docs:** SPEC-008 (sign-in kinds, pick grammar, places), SPEC-003 (chooser and names), the hub, the ledger; ADR-0149 accepted after use.

## Risks and traps
- The app login is unofficial: Blueair can change Gigya keys, hosts or answers. The preset's evidence date and fixed phrases make a break
  visible and cheap to fix.
- Gigya "pending registration" (since 2026-09-22): never finish it for the owner; show the phrase.
- `/r/initial` may list a state more than once. The library keeps the latest by `t`, while `[n=…]` takes the first; check against the real
  answer in S6.
- Telemetry requests sensors the device may not report (`voc`, `hcho`): fields only from the real answer.

## Remaining Work
1. ~~S1 to S5~~ built 2026-12-16 (SPEC-008 2.25, SPEC-003 2.138, ADR-0149 amendment). The read explorer offers `[n=…]`/`[name=…]` only
   (never `id`: a feed's picks must stay on the first item).
2. S6 with the owner on vertex: add Blueair from Cloud services, type the account, Test `devices`, then `status` and `air-hour`; pick
   values (`deviceInfo[0].states[n=fanspeed].v` and the like) and make panels from the real answer. Watch for: a Gigya answer that
   form-encoded login does not satisfy (the library sends multipart form data), a state listed twice (`[n=…]` takes the first), and the
   `s=` sensors the purifier really reports.
3. S7: after S6, curated Blueair panel templates (`templates.go`) and ADR-0149 marked as proven in use.
