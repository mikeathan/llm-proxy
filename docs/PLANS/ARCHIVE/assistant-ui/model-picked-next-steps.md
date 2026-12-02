---
status: complete
date: 2026-12-02
last_reviewed: 2026-12-02
related_specs: [SPEC-003, SPEC-001]
constitution_references: [V.2, V.3]
related_plans: [../cross-cutting/chat-scan-followups-handoff-2026-12-01.md, ../cross-cutting/feature-builder-tier-a-design.md]
evidence: Vertex spike 2026-12-02 (Qwen3.5 35B A3B, thinking off, 10 cases, table below); ADR-0095.
---

# Next steps the model picks, written by code

**Status:** complete (2026-12-02): v0.152.0 to v0.155.0 merged and deployed (#352 to #355, SPEC-003 2.96 to 2.99); the owner checked v0.155.0 live and it works. Archived. Owner's request (2026-12-02): suggestions after a chat should be dynamic, not a hard-coded rule table per tool, and
only for capability questions. The fixed `network_scan` rules (SPEC-003 2.95) are replaced, with no fallback (owner: less noise).

## Design (ADR-0095)

1. **Facts, not text.** A capability tool returns `models.FactsResult{Text, Facts}`: the text the model reads and typed values from its
   own result (addresses that parsed, port numbers, a scan's mode and canonical scope, check ids with the program's own title, the
   known/new/unlisted word and a device class from the closed table). The agent gives the model the text, and in an attended web chat
   keeps the facts and the names of the tools that ran for the end of the run.
2. **Gate in code.** Only an attended web chat, and only when a tool behind an action ran (`network_scan`, `network_findings`,
   `audit_start`, `host_check`, `agent_secrets_check`). A plain question asks nothing and adds nothing to the chat's request.
3. **One short request after the answer**, outside the agent loop (no completion tool: ADR-0003). It runs in `chat.Service` after the
   turn is saved and its end published, while the turn still holds its run-lane claim, so an automation cannot take the model slot and a
   new message or Stop cancels it at once (`replaceTurn`). The turn is marked answered, so `/active-runs` no longer reports it running.
   Input: the owner's message, the tools that ran, the facts, and the actions that fit (offered tools, facts present). Never the result
   text. Thinking off on a local model, 2048 tokens at most (a cloud model may still reason), 20 s.
4. **Code writes the chips.** The model answers `{"steps":[{"action","address","port","check"}]}`. Each pick is checked: the action is
   in the table and was offered; every value is one of the facts. Code writes the label and the sentence from the action's template.
   At most three; a step that repeats the owner's message, or a no-value action whose tool just ran, is dropped. Anything else is
   dropped silently: no chips is a valid outcome.
5. **One table to maintain:** `core/nextsteps` actions (id, what it does, tools it needs, values it takes, label and sentence).

## Spike (vertex, 2026-12-02, before building)

Ten cases with the planned prompt: every answer was valid JSON; 1.6 to 3.9 s; 281 to 393 prompt tokens, 20 to 94 out. Picks were
sensible (explain the open ports after a services scan, look closer and run the checks on the new device after a discover, explain the
two computer findings). Two faults, both caught by the planned checks: a value that was not a fact (a secrets count as a check id) and a
repeat of the tool that just ran.

## Steps

| Step | Acceptance |
|------|------------|
| 1. `models.FactsResult` / `StepFacts`; `core/nextsteps` (actions, prompt, parse + check), tests first | `go test ./internal/core/nextsteps/ ./models/` |
| 2. Tools return facts: `network_scan` (replaces `next_steps.go`), `network_findings`, `host_check` | their package tests |
| 3. Agent keeps facts and tools that ran (attended web chat only), `Agent.StepsRun` | `go test ./internal/core/assistant/` |
| 4. `chat.Completer` (moved from handlers, shared by the memory review and the timeline summary); `chat.Service` picks after the turn, publishes `next_steps`, cancel on Stop/new message, answered turns not running | `go test ./internal/core/chat/ ./internal/transport/http/handlers/` |
| 5. Frontend: payload has no `tool`; chips arrive after `session_completed` (the existing conversation filter keeps them to their chat) | `npm test`, `npm run build`, `e2e/assistant-next-steps.visual.spec.ts` |
| 6. SPEC-003 2.96, ADR-0095, prompt in `prompts`, learnings, handoff updated | `./scripts/check-agent-harness.sh` |

## Remaining Work

- Live check on vertex of v0.152.0 done 2026-12-02 (learnings, admin-ui); its three gaps are fixed in v0.153.0 (SPEC-003 2.97). Live
  check again after that merge: an audit question, an "Explain" chip from it, a computer check, a secrets check (no chips), and the
  "Finding next steps…" line.
- More actions when wanted (files in granted folders, reminders, Newsroom): one row each in `core/nextsteps` with its topic, a
  `toolTopics` row for the tool, and facts from the tool. File steps wait on the owner (file names may be agent-written: fixed steps only?).
- Chips are live only (not stored); unchanged from 2.95.
