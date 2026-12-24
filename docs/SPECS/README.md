# Specifications

Specifications define **behavioral contracts** — what a subsystem must do, not how to implement it.
This is the canonical SPEC catalog (there is no duplicate table in `docs/INDEX.md`).

Each spec has a stable ID (`SPEC-NNN`), version number, and status. Read the relevant spec before
modifying or extending the subsystem it describes. Lifecycle and change rules:
[`docs/SPEC-change-management.md`](../SPEC-change-management.md).

| ID | File | Title | Status | Constitution Refs |
|----|------|-------|--------|-------------------|
| SPEC-001 | `agent-loop.md` | Agent Loop | stable | II.4, II.5, II.6, II.7, II.8, II.10 |
| SPEC-002 | `tool-call-parser.md` | Tool Call Parser | stable | II.4 |
| SPEC-003 | `discovery-panel.md` | Admin UI (v2.100; formerly Discovery Panel) | stable | — |
| SPEC-004 | `memory.md` | Memory System | stable | II.12 |
| SPEC-005 | `orchestrator.md` | Orchestrator / Budget | stable | VI |
| SPEC-006 | `guardrails.md` | Guardrail Engine | stable | II.3 |
| SPEC-007 | `automation-dispatcher.md` | Automation Dispatcher | stable | — |
| SPEC-008 | `mcp-integration.md` | MCP Integration | stable | — |
| SPEC-009 | `communication.md` | Communication Connector System | stable | II.4, II.5, V |
| SPEC-010 | `agent-loop-strategies.md` | Agent Loop Strategies | stable | II.4, II.5, II.6, II.7, II.10, II.13 |
| SPEC-011 | `reminders.md` | Reminders | stable | II.2, II.14, V |
| SPEC-012 | `prompt-profiles.md` | Prompt Profiles | draft | II.13, II.3 |
| SPEC-013 | `newsroom.md` | Newsroom | stable | I.1, III.6, IV.6, V.2 |
| SPEC-014 | `network-security-terms.md` | Network Security Terms (Constitution I.5 to I.17) | stable | I.1 to I.17 |
| SPEC-015 | `runtime-and-data-terms.md` | Runtime and Data Terms (Constitution II.3, II.6, II.12) | stable | II.3, II.6, II.12 |
| SPEC-016 | `stack-boundaries.md` | Stack Boundaries (Constitution IV.6) | stable | IV.6 |
| SPEC-017 | `places.md` | Places | stable | I.1, II.15, IV.6 |

**Adding a SPEC:** take the next unused ID, write the sections (Intent, Functional Requirements, Data
Model, Behavior, Error Handling), add a row above, and follow `docs/SPEC-change-management.md`.
