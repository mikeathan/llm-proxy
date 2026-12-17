---
status: partial
date: 2026-12-17
last_reviewed: 2026-12-17
related_specs: [SPEC-008, SPEC-003]
related_plans: []
evidence: Owner, 2026-12-17 - "follow production ready site styles and rules as currently some pages feel like essays", "any text we keep that's too long trim down", "when done raise pr".
---

# Quiet UI text: handoff (2026-12-17)

**Branch:** `quiet-ui-and-lighter-step-up`, from `main`, pushed, one PR. Commit 1: the step-up change (ADR-0150), the CSP and the
Agents/stack intros. Commit 2: the text trim and this file.

**The rule used** (apply it to what is left):
- Text shown by default: one sentence, about 140 characters at most.
- Behind "More about this" or an (i) (`Panel` `info`, `InfoTip`, `ModuleSwitchNote` `details`): at most about 300 characters.
- An error: the cause and one next step. An empty state: a title and one action.
- Keep every fact that changes a decision: what is sent and to whom, what is kept, "asks for your passphrase", download sizes, and the
  wording the Constitution requires on screen (registered-not-located, "lookups, not traffic", Linux-only, guardrails-off "nothing was sent",
  Nearby names both datagrams).
- Delete text that restates the title or the obvious; move a real fact that is not needed on every visit behind the (i).

**Built and checked:** about 120 of the 140 single-quoted strings over 160 characters in `src/constants/` were rewritten (netaudit, radio,
panels, attention, labels, mcp, newsroom, security, stacks, storage, goals, weather), and the Security settings hints
(`SecuritySettings.vue`). Ran: `npm test` (4729 pass), `npm run build`, `npm run test:visual` (667 pass, e2e text assertions updated).

**Left, in order** (no owner decision needed, except the last):
1. Settings guides written in the template: `CommunicationSettings.vue`, `TelegramSetupHelp.vue`, `WebhookPanel.vue`,
   `SecureAccessGuide.vue`. Find them with a scan for template text nodes over 130 characters.
2. The remaining single-quoted strings over 160 characters: netaudit (8), radio (2), and one each in newsroom, webhookProblems, attention,
   storage, signIn, panels and mcp. Run the scan below.
3. Double-quoted and backtick strings over 150 characters in `src/constants/` (newsroom, radio, panels, radioIdentity, labels, canvas,
   dashboard): many are template functions, not prose; trim only the prose.
4. **Owner:** the Network Help page (`HELP_SECTIONS` in `netaudit.ts`, 35 paragraphs) and the proxy guides (`proxyGuides.ts`, 19; ADR-0134
   keeps vendor commands verbatim) were left as documentation. Decide whether Help should be cut too.

**Traps:** unit tests and the e2e specs (`e2e/*.visual.spec.ts`) assert on phrases with `toContain`/`toContainText`; change the phrase in
both. Some constants are arrays or joined strings (`ROUTER_LOG_SETUP_STEPS`), not `export const X = '...'`.

**First command:**
`cd frontend && python3 - <<'EOF'` with a regex `'((?:[^'\\\n]|\\.){160,})'` over `src/constants/*.ts`, printing file, line and length.
