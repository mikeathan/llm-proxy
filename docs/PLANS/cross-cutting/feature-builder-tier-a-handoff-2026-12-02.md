---
status: partial
date: 2026-12-02
last_reviewed: 2026-12-03
related_specs: [SPEC-003, SPEC-007, SPEC-006, SPEC-008, SPEC-009, SPEC-001]
constitution_references: [I.5, II.3, III.3, V.2]
related_plans: [feature-builder-tier-a-design.md, feature-builder-examples.md, feature-builder-plugins.md, sources-and-panels.md, services-and-panel-fixes.md]
evidence: git log origin/main 2026-12-03 - dc442692 (#356, v0.156.0), 35fbef2a (#357, v0.157.0), a1e44421 (#358, v0.158.0) merged; the owner reports v0.158.0 deployed on vertex. Rewritten 2026-12-03 from the Tier A handoff of 2026-12-02 and the Remaining Work of services-and-panel-fixes.md, so one list holds every owner check.
---

# Feature Builder, sources and panels: the owner's checks (handoff)

**Status:** partial. Nothing is left to build without the owner. Tier A (A1 to A7, the draft card, model-picked next steps, Change it),
the MCP guide, HTTP sources, dashboard panels and the service-with-reads rework are all merged and deployed. What is left is the owner's live
checks below, the G3 script list, and the archive after them. Design: [feature-builder-tier-a-design.md](feature-builder-tier-a-design.md).

## Branch and commit state

- On `main`: #356 (v0.156.0, `dc442692`), #357 (v0.157.0, `35fbef2a`), #358 (v0.158.0, `a1e44421`). The owner reports v0.158.0
  deployed on vertex.
- #359 (v0.159.0, `fbe3bcf9`): panel buttons, `panel_tools`, reads from an API description and services on the capability panel (ADR-0099,
  plan [panel-actions-and-service-discovery.md](panel-actions-and-service-discovery.md)). The owner reports it merged and deployed on 2026-12-03.
- Branch `services-next-steps-and-card-sizes` (off `fbe3bcf9`), v0.160.0 (ADR-0100): next steps after the owner's services, a source
  draft that adds reads, the source tool's words, and panel card widths. Its PR state is in the PR; it is not merged.
- A stash named `stale-newsroom-x-search-source-2026-11-30` may still hold old copies of work already on `main`. Drop it when you agree.

## Checks run

Each PR's checks are listed in its SPEC entry (SPEC-003 2.100 and 2.101, SPEC-008 2.1 and later). For #359 (v0.159.0): `go test ./...` in `backend`, and
`GOWORK=off go test ./...` in `stacks/agents` and `stacks/sdk`; `npm test`, `npm run build`, the visual specs `agents-tools`,
`assistant-capabilities` and `sources-panels`; the complexity check; `./scripts/check-agent-harness.sh`. **Not run by an agent:** any check on vertex, a cloud model, or the full `npm run test:visual`
(about 20 specs already fail on a clean tree).

## The owner's checks on vertex, in order

**Tier A (v0.156.0)**

1. Draft in chat: "Scan my network every night at 2". Press **Change it**, change the hour, and Create. The automation's page should show
   the draft's tools ("May use" in Edit's review). Edit it once more and check the tools are still there.
2. In a workspace whose guardrails turn the terminal off, ask "What can you do?". `execute_terminal_command` should read "not available"
   and name the Agent Guardrails switch.
3. Name a device and ask about its address: "(name)" should appear beside it. Reload a chat that has chips and a draft card: both should
   stay. Lift a draft automation's tool limit and save: the passphrase dialog should open.

**Owed from earlier PRs**

4. #349: Stop while a model loads; check the stopped chat in the list; check the Telnet false alarm (a services scan on .125).
5. #348: `audit_start` in a chat; the grouped Automations page in a browser. A7: the folder setup card in the browser.

**Sources and panels (v0.157.0 and v0.158.0)**

6. **Jellyfin.** Edit the `jellyfin` source:
   - set the base to `http://192.168.50.10:8096`;
   - add the reads `counts` → `/Items/Counts`, `playing` → `/Sessions` and `info` → `/System/Info`;
   - test each read and pick its values from the tree.
   The sealed key is kept because the host is unchanged. A read of the root should say "a web page, not data".
7. **TV panel.** Ask the chat to change it. Expect one draft saying "Replaces your panel", using `last_24_hours` with `time`. Press
   Replace: the card should keep its place and show "as of".
8. **Card settings.** Set the TV panel to "When I open it" and check that it reads only on Refresh. Delete a test panel from its card.
9. **Draft a source.** Ask "set up a source for my Jellyfin". The card should show the host in full, and "Set it up" should open the form
   filled in, with no key.
10. **Optional, example 32** ([examples](feature-builder-examples.md)): a source on `https://api.github.com` with one read per repository
    (`/repos/<owner>/<repo>/releases/latest`, value `tag_name`), then ask for a panel of release versions. No agent has tried this
    live.

**Panel buttons, panel_tools, Find reads, your services (v0.159.0, #359)**

11. **Your services.** Open the assistant and its "What I can do here" list. "Your services" should list each MCP server and HTTP source,
    with `jellyfin` ready and its reads as suggestions. Switch a source off: its line should say off. Its link should open Agents · Tools.
12. **Find reads.** In the `jellyfin` source form press **Find reads in its API description** (passphrase). If nothing is found, try
    `/api-docs/openapi.json` as the path. Tick two reads, add them, test them and save. Do the same for Immich or Pi-hole if they are
    connected. Pi-hole may publish YAML only, which says "add reads by hand".
13. **Panels may read it.** On a server set to Ask, tick one read-only tool (passphrase). Then ask for a panel from that tool: the draft
    should no longer be refused, while a chat call still asks.
14. **A panel button.** Ask the chat for a panel with a button that calls a harmless tool of an MCP server. The draft card should list the
    button and its exact call. Add it, press the button: a confirm with the call, then the passphrase, then one line of answer, and the card
    reads again. Press it twice quickly: the second press should say to wait. Agents · Activity should show "You pressed a panel button".
15. **Decisions to confirm:** B2 (a button may call an Ask server's tool) and O1 (the common description paths), in the plan.

**Next steps after services, source drafts, panel widths (v0.160.0, ADR-0100)**

16. **Next steps after a source.** Ask "What does jellyfin say about items?". After the answer, chips should offer another saved read
    (never `items` again), "Add a read to jellyfin" and, with panels on, "Put jellyfin on a panel". The log line "next steps picked" names
    them. After a Nodeherder question: "What else can nodeherder do?".
17. **A read for movies.** Press "Add a read to jellyfin" (or ask "list all movies in jellyfin"). The model should say which read is missing
    and draft it, without trying `fetch_url`. The card should say "Change to a source". "Set it up" should open the form with the old
    reads, the new one and the same sign-in, and no key typed. Test the new read and save. Expected path:
    `/Items?IncludeItemTypes=Movie&Recursive=true&SortBy=SortName&EnableImages=false&EnableUserData=false` (not run against the server).
18. **Panel width.** Add a one-reading panel (a Nodeherder reading) from the chat: its card should land on Home at a quarter of the row,
    with Refresh and Settings as icons. Cards already placed keep their width: set it once with Edit, then the S, M, M+, L, Full control on the card.

**Not a check**

19. **G3:** no reviewed nmap script beyond the current 15 has been proposed. These are the 13 in `checkTable`, `sslv2` and
    `ssl-heartbleed`, plus the two deep-check scripts. Name a script when you want one and it gets the same review.

## After the checks

Harvest and archive `feature-builder-tier-a-design.md`, `feature-builder-examples.md`, `sources-and-panels.md`,
`services-and-panel-fixes.md` and `panel-actions-and-service-discovery.md` (`documentation-stewardship`), then delete this handoff. The plugins plan (Tier D) stays: it is gated on asking
the owner again.

**Possible next builds** (none started; each needs the owner's yes): reading YAML API descriptions (ADR-0099 left it out, since it needs a
parser dependency); buttons with arguments typed at press time (ADR-0099 fixes them when the panel is saved).

## Traps

- An automation update replaces the whole automation (pitfall 83): a new field goes in the list, in the form's data and in its payload.
- A new start field for the automation form goes in `AutomationStart`, in `AutomationsView`'s `start` and in the form. The component test
  passes `start` straight in, so it cannot catch a view that drops it (learnings, admin-ui).
- A list tool fits its output to `proxy.ResultCap(ctx)` and draws facts only from what it listed (pitfall 82).
- `host_check` is hidden in a connector chat as well as in an unattended run.
- The model never supplies an nmap flag (`nmap/argv.go` header); a profile is a row in the mode table.
- Test `stacks/agents` and `stacks/newsroom` with `GOWORK=off go test ./...`. A fresh worktree needs `npm ci` in `frontend/`.
- A source with no reads (from v0.157.0) fails Validate and is not offered, by design (S3, no conversion code).

## First step

Item 1 on vertex.
