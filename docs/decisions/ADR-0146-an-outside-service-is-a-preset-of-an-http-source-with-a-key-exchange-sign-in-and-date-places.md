---
id: ADR-0146
title: An outside service (Garmin first) is a preset of an HTTP source, with a key-exchange sign-in and date places
status: proposed
date: 2026-12-15
subsystems: [mcp, admin-ui]
supersedes:
superseded_by:
---

# ADR-0146: An outside service (Garmin first) is a preset of an HTTP source, with a key-exchange sign-in and date places

## Context
On 2026-12-15 the owner asked to see their own Garmin stats in a panel. They want it built so that more services can be added later, not as a
one-off ("stacks maybe or something else"). Plan: [garmin-and-service-presets.md](../PLANS/cross-cutting/garmin-and-service-presets.md).

What Garmin offers, read 2026-12-15:
- Garmin's **Personal API** tier is for one person's own data.
  - The person makes a key themselves at `connect.garmin.com/app/settings/personalApiToken`, valid 30, 90 or 180 days or a year. No approval
    step is needed.
  - The key is exchanged for an access token: `POST https://personal.connectapi.garmin.com/personalapitoken-service/personal-api/personal-api-key/token`
    with `Authorization: ApiKey <key>`. The answer is a bare JWT that lasts 24 h, and there is no refresh token.
  - Data reads are GETs with `Authorization: Bearer <jwt>`. Their paths carry dates (`YYYY-MM-DD`), for example
    `/usersummary-service/v2/dailysummaries?startDate=…&endDate=…`.
  - Delivery is pull only, so no public endpoint is needed.
- Sources: [developer.garmin.com Personal FAQ](https://developer.garmin.com/gc-developer-program/personal/personal-faq/), and Garmin's own
  example [garmin/connect-personal-api-python](https://github.com/garmin/connect-personal-api-python).

The HTTP source (ADR-0097, ADR-0098) already does nearly all of this: a base address, sealed sign-in, named reads, picked fields, units, a
certificate pin, and panels and panel templates. It is missing three things:
1. a sign-in that trades a key for a short-lived token;
2. a read path that names a day;
3. a way to add a known service without typing it in.

ADR-0097 already turned down one stack per device.

## Decision
We will add outside services to the Agents stack's HTTP sources, not as new stacks. There are four parts.

1. **A key-exchange sign-in (`exchange`).** A new `mcpclient.AuthKind`.
   - The sealed value is the owner's key. The kind holds a token path on the **same scheme and host** as the base address, a header template
     for the exchange (`ApiKey {key}`), and where the token sits in the answer (the whole body, or a JSON field).
   - The token is held **in memory only**, one per source. It is fetched again when it has less than an hour left (from the JWT `exp`, read
     without trusting it for anything else) or after a 401, once.
   - Only one exchange per source runs at a time. A failure is a fixed phrase that never holds the key or the token.
   - The model never sees or sets any of this, and `propose_source` cannot draft an `exchange` sign-in. Only a preset (part 3) or the owner's
     form can.
2. **Date places in a read path.** There is a closed set of server-filled places:
   - `{date:today}`
   - `{date:yesterday}`
   - `{date:-N}`, with N from 1 to 31
   - `{date:month_start}`

   Each is filled as `YYYY-MM-DD` in the owner's time zone. A label may not start with `date:`, so these never clash with ADR-0110's
   `{label}` places. The filled value matches the chain's `safeValue`, so it can never change the shape of an address. The model still picks
   only a read's name.
3. **Presets: a fixed list in the repo of known services.** A preset holds:
   - the base address and sign-in kind;
   - named reads, each with fields seen in a real answer;
   - the shortest refresh it allows;
   - the panel templates (ADR-0113) that go with it;
   - a "chat may read it" default;
   - an evidence line.

   "Add a known service" in the sources form copies a preset into an ordinary source. From then on it is the owner's own entry, to edit,
   test and save with the passphrase (Constitution I.5, unchanged). A preset is data, the same way `panelTemplates` are: a new service
   needs no new code unless it brings a new sign-in kind.
4. **A source can have a floor and can stay out of chat.**
   - `every` (seconds, 0 or 30 to 86400) is the least time between two requests for one read. Garmin's is 900.
   - `panels_only` keeps the source out of chat: no `source__` tool is offered, a chat call is refused, and the capability panel lists no reads
     for it. Panels and Test still read it. Garmin's preset ships with it on.
5. **A panel of a read's picked values.** A source's screen offers a panel for each read that has picked values and no usual panel already
   covers it: one number piece per value, refreshed no faster than the source's floor. A source kept out of chat has no chat to draft a panel
   with, so this is how it reaches the dashboard. It shows only what the owner tested and picked.

`{date:today}` uses the service's local time zone, the same clock the reader uses.

## Consequences
- A Garmin panel takes about four steps: make a key, Add Garmin, paste the key, Test and pick values, Save. After that, "Add a panel: garmin today".
- The next services are a preset each:
  - a key-and-header service: Oura's personal token, Intervals.icu's API key, a self-hosted Home Assistant;
  - a key-exchange service like Garmin's.

  A service whose sign-in is an **OAuth redirect** (Strava, Withings, Fitbit, Google) needs more: a callback route open to the browser
  (an entry in Constitution I.5's allowlist) and a stored refresh token. That is a new decision, not covered here.
- Health data is personal data. With `panels_only` on by default, Garmin values reach only the screen. Reasons:
  - Garmin's terms about AI use were not read (see the plan's open items);
  - a cloud model would receive them, and there is no privacy firewall yet (`cloud-privacy-firewall.md`).

  The owner can turn chat on for a source, and the form then says plainly which model the data would go to.
- No new listener, no public endpoint and no background loop. A read happens only when a card on screen refreshes, or a chat asks if the
  owner allowed it. An expired key is shown on the card as a fixed "key expired" message. A notice when it is close to expiring is planned
  (plan phase 5).
- Garmin's answer fields are not recorded yet: Garmin's Swagger page draws in the browser and was not read. Garmin's templates therefore come
  only after the owner's first real Test (plan phase 0), following the panel-template rule "nothing is guessed".

## Alternatives considered
- **A Garmin stack, or a "Health" stack.**
  - Against: one stack per service is what ADR-0097 rejected. A stack would also repeat the sealed key, the guarded client, units and panels.
  - It becomes right only if a service needs what a source cannot do: keep its own history beyond what the service returns, sync in the
    background, or take pushes. That is recorded as plan decision G6, deferred until a need is seen.
- **An MCP server for Garmin (community `garmin-mcp` servers).**
  - These sign in with the owner's Garmin password through the unofficial Connect web login, which goes against Garmin's terms and breaks
    when Garmin changes it.
  - The official Personal API makes this unnecessary.
- **The owner pastes a 24 h token as a bearer source.** It works for a day, then the card fails every morning.
- **The model types the dates into a read.** Turned down for the same reason as model-typed paths (ADR-0098): the model chooses a read,
  never what goes into the address.

## Links
- Plan [garmin-and-service-presets.md](../PLANS/cross-cutting/garmin-and-service-presets.md)
- ADR-0097, ADR-0098, ADR-0110 (chained places), ADR-0113 (panel templates), ADR-0114 (key in the address)
- SPEC-008 2.2
