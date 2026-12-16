---
id: ADR-0149
title: A cloud service signs in with declared steps, and a read can pick a list item by name and send times as epoch seconds
status: accepted
date: 2026-12-16
subsystems: [mcp, admin-ui]
supersedes:
superseded_by:
---

# ADR-0149: A cloud service signs in with declared steps, and a read can pick a list item by name and send times as epoch seconds

## Context
**Approved by the owner on 2026-12-16**, as written here (owner-written steps, presets that fill the form in, "Sources" on screen, public
client keys in presets). Built per the plan.

On 2026-12-16 the owner asked how to add their Blueair air purifier (Blue Pure 311i Max, 3350i), and then asked for the general case: "the
ability to add a cloud-based device … a generic solution … is it just an API key and a base URL?". Plan:
[cloud-service-sign-in.md](../PLANS/cross-cutting/cloud-service-sign-in.md). Research is in `docs/learnings/mcp.md` (2026-12-16, two entries).

An HTTP source (ADR-0097, ADR-0098) already reads a cloud service: base address, named reads, GET or POST (ADR-0115), chained reads (ADR-0110),
picked fields, panels, a floor and panels-only (ADR-0146). What differs between cloud services is **how they sign in**:

| Pattern | Examples | Today |
|---|---|---|
| A fixed key or token, plus a base address | Home Assistant, Awair, PurpleAir | yes (bearer, header, basic, key in the address) |
| A key traded once for a short-lived token, on the same host | Garmin | yes (`exchange`, ADR-0146) |
| An app login: email and password, then a chain of token trades, on more than one host | Blueair, many vendor app clouds | **no** |
| OAuth: the owner approves in the vendor's page, a refresh token is kept | Netatmo, Ecobee, SmartThings, Withings | no (needs a callback route, Constitution I.5) |
| Every request signed with a secret (HMAC) | SwitchBot, Tuya | no |

Blueair, read from `dahlb/blueair_api` (MIT, v2.1.5, 2026-11-25; the maintainer of the `ha_blueair` Home Assistant integration):
1. `POST https://accounts.<region>.gigya.com/accounts.login`, a form with the app's public Gigya key, `loginID`, `password`, `targetEnv=mobile`,
   answers `sessionInfo.sessionToken` and `sessionInfo.sessionSecret`.
2. `POST …/accounts.getJWT` with `oauth_token`, `secret` and `targetEnv` answers `id_token`, a JWT of about 5 minutes.
3. `POST https://<api-id>.execute-api.<aws-region>/prod/c/login` with the headers `idtoken: <jwt>` and `Authorization: Bearer <jwt>` answers
   `access_token`. Its `username` claim is the user id that the read paths need.
4. Reads: `GET /c/registered-devices`; `POST /c/<user_id>/r/initial` with a JSON body that names the device uuid (its `states` are a SenML list,
   `[{"n":"fanspeed","v":37,"t":…}]`); `GET /c/<user_id>/r/telemetry/5m/historical?did=…&from=<epoch s>&to=<epoch s>&s=…`. REST alone gives the
   current values; the library's MQTT stream is optional.

There are three gaps besides the sign-in:
- a field cannot name "the item of a list whose `n` is `fanspeed`", because the `pick` grammar has no filters;
- read paths can hold dates (`YYYY-MM-DD`), but not epoch seconds;
- a value from the sign-in (the user id) cannot fill a read path.

## Decision
Cloud services stay **sources of the Agents stack**, not a new stack. They are presets of an HTTP source, as ADR-0146 decided. We add three
general pieces. **The code knows how to run sign-in steps, and no vendor's addresses.** Every address and value lives in the owner's source, where
they can be edited. A preset only fills the form in.

1. **Sign-in steps (`steps`), a new `mcpclient.AuthKind`, written by the owner or pre-filled by a preset.**
   - **Steps belong to the source.** The steps are stored with the owner's source, beside its base address and reads. A preset (part 4)
     copies ready-made steps into the form. From then on they are the owner's, to read and change, as with every preset since ADR-0146.
     The owner can also write steps from nothing, for a service no preset knows, and add it without a release.
   - **What a step is.** A source has 1 to 4 steps, and each step has:
     - a method (`POST` or `GET`) and an address, under the same address rules as a source's base address;
     - a body (none, form or JSON) and headers;
     - named results, at most 8 in all. Each is taken from the answer by a `pick` path, from a response header, or from a claim of a JWT result
       (read without checking the signature, the same way as `jwtTimes`). A result is a secret unless the owner marks it as a plain value.
   - **What fills a step.** Only closed places, and nothing else is substituted or run:
     - `{secret:name}`: the owner's sealed values (an email, a password, a key);
     - `{value:name}`: the source's plain values, saved in the clear and shown in the form. Examples: a region (`eu1`), or an app's public
       client key. A preset may offer a short list of choices for a value, such as the regions.
     - `{step:name}`: an earlier step's result.
   - **What the steps produce.**
     - The headers that every read sends, as templates, for example `Authorization: Bearer {step:access_token}`.
     - The plain results, such as `user_id`, which a read path can use as `{auth:user_id}`. Each passes the read chain's `safeValue` check, so
       it can never change the shape of an address. A secret or a secret result can never be put in a read's path, body or query; only the
       sign-in steps and the read headers carry them.
   - **The owner's secrets are sealed together.** They are sealed as one value with the passphrase (Constitution I.5, unchanged), never sent
     back to the screen, logged or put in an error.
   - **Tokens.** Tokens are held **in memory only**, one set per source, as the `exchange` sign-in holds its token. A token is renewed before
     its `exp` (60 s before, or at half its remaining life when that is shorter) or before a lifetime written in the step. After a 401 it is
     renewed once. Only one sign-in per source runs at a time.
   - **Failures and limits.**
     - A failure is a fixed phrase, never the answer. A step may map an error code in the answer to a phrase the owner wrote (a preset fills one
       in: for Blueair, "pending registration" becomes "Finish setting up your account in the Blueair app"). That phrase is shown as text,
       never as markup.
     - A sign-in step is never tried again on its own.
     - A 429, or a status the source names as a rate limit (Blueair's 229), stops reads of the source until its floor has passed.
   - **Steps never write.** Steps are for signing in. A preset never copies a flow that changes the owner's account (such as the library's
     automatic `setAccountInfo` and `finalizeRegistration`); the owner is asked to do it in the vendor's app.
2. **Safeguards for steps the owner writes.**
   - **The model is kept out.** The model never sees, drafts, edits or chooses steps, secrets or plain values (`propose_source` cannot draft a
     `steps` sign-in, and no agent tool changes one). Saving needs the passphrase, as for every source.
   - **The form names every host that receives a secret.** For Blueair it reads: "Your password is sent to accounts.eu1.gigya.com".
   - **Moving a step clears the secrets.** Changing the host of a step that carries a secret, or putting a secret into another step, clears
     the sealed secrets and asks for them again. A saved source can never be quietly changed to send the password somewhere new.
   - **No secret in plain text across the internet.** A step that carries a secret must use `https`, unless its host is on the home network.
   - **Test runs the steps one by one.** For each step it shows the status and which named results were found. It shows the values of plain
     results only, never a secret or a token.
   - **The network.** Every step goes through the same guarded client as a read (`network.HTTPClient()`, Constitution I.2), with the read's
     timeout and size caps.
3. **A list item by name in a `pick` path: `[key=value]`.** `states[n=fanspeed].v` is the first item of `states` whose `n` is the text `fanspeed`.
   It matches one key against literal text: no wildcards, no expressions, and nothing that runs. The grammar stays closed (`pick` package
   comment). A path with no match is "not in the answer", as now.
4. **Epoch places in a read path:** `{epoch:now}` and `{epoch:-N<unit>}`, where the unit is `m` (1 to 1440), `h` (1 to 168) or `d` (1 to 31).
   Each is filled with whole seconds since 1970. Places use the same closed-set rule as the date places (ADR-0146 part 2); a label may not start
   with `epoch:` or `auth:`.
5. **Presets fill the form in; they hard-code nothing.** A preset (`stacks/agents/presets.go`) is a ready-made source:
   - its base address, steps, plain values and choices;
   - its reads, floor and panels-only setting;
   - an evidence line.

   Choosing it copies all of that into the form, where every address can still be changed: if the vendor moves its servers, the owner fixes
   the address without waiting for a release. Blueair is the first preset written with steps. A login provider shared by many brands
   (Gigya, used by Blueair) needs only its addresses and keys changed per brand.

**What the owner sees.** On screen, the module and its sections are called **Sources**, not "HTTP sources". The code ids (`sources`, the
`source__` tools, the stored config) do not change. The chooser for a new source has three groups:
- *Found on your network* (ADR-0148);
- *Cloud services*, the presets, each saying how it signs in: "your account email and password", "a key you make", "a token";
- *Your own address*.

A sign-in kind **Sign-in steps** sits beside None, Bearer, Basic, Header, Key in the address and Key trade, for writing steps by hand. For a
preset, the form opens on its values first (for Blueair: email, password and the region list). The steps sit below, folded, for reading or
changing. Then Test, pick values, and Save.

## Consequences
- **A new cloud service needs no code** when it signs in with a key, a token, a single key trade or an app login. The owner writes it in the
  form, or a preset fills it in (one entry in `stacks/agents/presets.go`, with an evidence line and a real Test before any field is picked,
  the rule of ADR-0146). Blueair is the first preset with steps. The `exchange` sign-in stays as it is; it could be written as a one-step `steps` later, but stored sources are not migrated.
- **OAuth and request signing stay out.** OAuth needs a browser callback route open before sign-in, which is an entry in Constitution I.5's
  allowlist, plus a stored refresh token: its own ADR. Request signing (SwitchBot, Tuya) is a small separate sign-in kind, added when a device
  needs it.
- **An app login is unofficial.** The vendor can change it without notice. A preset records its evidence and the date it was read; when it
  breaks, the card shows the fixed phrase and the preset's data is fixed in one place. This is a choice the owner makes per preset: ADR-0146
  turned down Garmin's unofficial password login because an official key existed. Blueair has no official way in.
- **The account password is a stored secret**, sealed like every source sign-in. Default to `panels_only` for presets that hold a
  password, so the values reach the screen and not a cloud model.
- **Public app keys in presets.** A vendor's client key, such as Gigya's, ships in the vendor's app and in open-source clients. In a preset it
  is a plain value. Written in the repo, it may trip the gitleaks hook. Either the hook gets a narrow allow entry for `presets.go`, or the
  preset leaves the value empty and the form says where to find it. To be decided in the plan (S0).
- **An owner-written step can send a secret to any host the owner types.** That is the owner's own choice, made with the passphrase. The
  form names those hosts, and a host change clears the secrets, so a source saved for one host cannot be quietly pointed at another.
- **No new listener, no background loop and no MQTT.** Reads happen when a card refreshes, no faster than the source's floor (Blueair: 300 s,
  its own update interval).

## Amendment (2026-12-16, as built in S1 to S5)
- **A chained read may be a POST** and take the other read's value inside a string of its JSON body: this amends ADR-0115's "a read that
  follows another is a GET". Blueair's status read needs the device id in its body. A body place is `{label}` with no quote, colon or
  bracket, so JSON's own braces are never taken for one; a value is filled only if it passes `safeValue`, so it cannot leave its string.
- **Secrets are typed all together or not at all.** The stored ones are never opened to be merged, so changing the password means typing
  the email too. They are kept while the secret names are the same and no step sends one to a new host.
- **`send` may not hold a secret**: a secret goes only to the steps' hosts, which the form names.
- **A preset may pick one value** when a later read of the same preset is chained on it, and when the code that consumes the answer
  confirms the value (Blueair's `devices[0].uuid`, from `util_bootstrap.py`). Every other value is still picked from a real answer.
- **Blueair preset facts** (read 2026-12-16 from `const.py`): EU accounts sign in at `accounts.eu1.gigya.com`. The API is
  `hkgmr8v960.execute-api.eu-west-1.amazonaws.com/prod` (eu-west-1, not eu-central-1). 229 and 429 mean slow down. The preset covers EU
  accounts only; another region is a different preset or the owner's edit of the step and base addresses. The app's public Gigya key ships
  in `presets.go` with a gitleaks allow entry for that value in that file only (`condition = "AND"`).

## Alternatives considered
- **A "Cloud devices" stack, or one stack per vendor.** ADR-0097 and ADR-0146 already turned this down. It would repeat the sealed values,
  the guarded client, the reads and the panels.
- **Run the vendor's Python library (a sidecar, or in the sandbox).** It needs Python 3.14 and aiohttp next to a Go service, the owner's
  password leaves our sealed store for another process, and every vendor brings its own library. A community **MCP server**, where one
  exists, can already be added through the Agents stack's MCP client without this ADR.
- **A scripting language for sign-in (JavaScript, Lua, templates with logic).** This would let data run code, which is what Constitution II.3
  keeps in the sandbox. Closed places in declared steps cover the app logins seen so far.
- **Steps only from presets in the repo (the first draft of this ADR).** Safer, but every new service and every moved address would wait
  for a release, and the owner asked for a generic way in (2026-12-16: "i was hoping for generic one"). Chosen instead: owner-written steps
  with the safeguards of part 2, and presets as a starting point.
- **Home Assistant as the only route to vendor clouds.** It works today with no code (a bearer source on HA's REST API), and it is the
  recommended route while this ADR waits. It needs a Home Assistant install and HACS integrations, so it is not the general answer.

## Links
- Plan [cloud-service-sign-in.md](../PLANS/cross-cutting/cloud-service-sign-in.md)
- ADR-0097, ADR-0098, ADR-0110 (chained reads, `safeValue`), ADR-0115 (POST reads), ADR-0146 (presets, `exchange`, date places), ADR-0148
- Evidence: github.com/dahlb/blueair_api (`http_aws_blueair.py`, `const.py`, `device_aws.py`, `intermediate_representation_aws.py`, its MQTT notes),
  github.com/dahlb/ha_blueair (README "Current (AWS) models"; issue #390), blueair.readthedocs.io (the older library, not used)
