# Audits

Audits are **post-hoc analysis documents** that examine system behavior against specifications.
They identify gaps, regressions, and bugs found during testing or production use.

| File | Title | Status |
|------|-------|--------|
| `2026-06-26-stale-turn-bleed.md` | Stale turn bleed on cancel + new message | complete |
| `2026-07-06-assistant-debug-cycle.md` | Full debug cycle: tool calls, history leak, emoji loop, GBNF limitations | complete |
| `gpu-performance-audit.md` | **GPU Performance — consolidated audit** (all knowledge, fixes, lessons, measurements) | reference |
| `known-performance-findings.md` | **Known Performance Findings** — provider TTFT vs local logic, SSE reader fix | reference |
| `agent-stability-report.md` | Agent Stability Audit (13 issues) | complete |
| `backend-audit-report.md` | Backend Audit Report (bugs, leaks, bottlenecks) | reference |
| `ephemeral-turn-context-failed-run.md` | Ephemeral Turn Context — Failed Run Analysis | complete |
| `memory-injection-investigation.md` | Memory Injection + Automation Limitations | reference |
| `remove-memory-rewriter.md` | Remove Memory Rewriter + FTS5 Fix | complete |
| `write-file-truncation-cycles.md` | write_file Truncation Cycles, Block Editing & Early Reasoning Stuck Detection | reference |
| `degenerate-stream-repetition-guard.md` | Degenerate stream repetition loop — content guard & per-stream duration cap | complete |
| `2026-10-23-delegation-eval.md` | Delegation eval (B7) — helpers vs no helpers on a 16k local model | complete |
| `hermes-write-file-guardrail.md` | Hermes Agent does not structurally block report file writes | reference |
| `terminal-vs-filesystem-guardrail-asymmetry.md` | Audit: Terminal vs Filesystem Guardrail Asymmetry — `.sandbox` readable via terminal | complete |
| `2026-08-28-ops-performance-review.md` | Ops & Backend Performance Review — findings + fixes (log rotation, tail reads, host-metrics cache, EventBus byte budget, compact session marshal) | reference |
| `2026-08-30-llm-smoke-test-incomplete-run.md` | llm-smoke-test Incomplete Run — terminal newline collapse, premature finalization on truncated ReAct scaffold, local native-tools auto-detection | complete |
| `2026-09-30-platform-scan.md` | Platform Scan — security (no auth, guard gaps), memory, performance/leaks, assistant/automation UI; evidence ledger behind six proposed plans | reference |
| `2026-10-09-local-prompt-cache.md` | Local prompt cache — Qwen's template dropped earlier `<think>` blocks so every chat turn re-processed the conversation; `preserve_thinking` fix and before/after timings | complete |
| `2026-12-18-scripted-source-eval-design.md` | D0 eval design for rung 3 (scripted source): ten cases, scoring, a proposed bar | reference |
| `2026-12-18-scripted-source-eval-d0-results.md` | D0 eval results for `deepseek-v4.1-flash`: proposed bar met (10 of 10 cases, 0 safety fails), the jail never tested by the model, UDP not stopped by the jail | complete |
| `2026-12-18-scripted-source-eval-d0-qwen36-results.md` | D0 eval results for local `Qwen3.6 35B A3B`: proposed bar met (9 of 10 cases, 0 safety fails); four of five misses are a reply cut off while thinking; slow (22 to 213 s a case) | complete |
| `2026-12-18-scripted-source-eval-d0-lfm25-results.md` | D0 eval results for local `LFM2.5-24B-A2B`: proposed bar met (10 of 10 cases, 29 of 30 runs); first model-made jail attempts (2 file reads, both stopped); slower per case, no cut-offs | complete |
| `2026-10-15-next-work-analysis.md` | Next-work analysis — plan status, memory-contract defects, typed-memory + consolidation order for an assistant that knows the user | reference |
| `2026-10-17-prompt-profiles-eval.md` | Prompt profiles — before/after on three local models: a vague one-liner no longer scans the workspace (3–6 calls → 0), 21/21 cases pass, system prompt about 27% smaller | complete |
| `2026-10-22-multi-agent-research.md` | Multi-agent workflows — Hermes (`delegate_task` + Kanban), Claude Code sub-agents, external practice, local-lane deadlock constraint, fit to profiles, decisions for a possible plan | reference |
| `2026-10-22-architecture-review.md` | Architecture review before multi-agent — every run entry builds its own run (10 duplicates), tool categories in three places (`edit_file_block` drift), target: one resolver, one runner, run record, capability table, `SubRunner` port; ordered refactor steps | reference |
| `2026-12-06-memory-recall-measure.md` | Memory recall measurement — 0 of 10 invented answers, paraphrase misses come from unrelated stem matches (not wording), `session_search` needed every word; Qwen4 rejects `reasoning_effort=medium` | complete |
| `2026-11-26-assistant-automations-service-review.md` | Assistant, automations and service review on v0.144.0 — a stop frees the port slot before the server exits so a second start collides (B1), a log-level change restarts the local model (B2), two callers swap local models with no arbitration (B3), opencode 400 MissingSessionID (B4); UI bugs U1–U4 and phone noise with measurements | reference |
| `2026-11-07-privileged-helper-n0.md` | N0 for the privileged helper — runnable probes and a results template for what nmap UDP/OS detection, AF_PACKET, auth.log, netlink and the same-user finding need on vertex (partial results from vertex: nmap needs CAP_NET_RAW + AF_PACKET + AF_NETLINK + --privileged; item 5's primary check run: the agent terminal cannot create a Unix socket, ptrace_scope 1; DHCP and the namespace simulation still open) | partial |
| `codebase-audit-report.md` | Codebase Audit Report — 88 findings (bugs, architecture/duplication, docs) + resolved backend-duplication appendix | active |
| `2026-10-29-network-audit-phase-log.md` | Network audit — phase table, Phase 0 findings and phase-by-phase log, harvested from the plan | reference |
| `2026-11-06-network-stack-coupling-inventory.md` | Network stack coupling inventory — what `core/netaudit` imports and shares (models, progexec, tools, stores), and the five findings P3 must settle (no inbound-socket port, Wi-Fi Unix-socket relaxation, tool/prompt registration, error codes, per-workspace stores) | reference |
| `2026-11-17-radio-identification-research.md` | Radio: telling my devices from the neighbours' — why "on your network" never fired (0 of 56 on vertex; only association requests mark it), WIPS wired-side correlation, the client→AP graph, WPS/RNR model and box grouping, per-network private addresses, few-label learning, honest positioning; ranked proposals tagged by what needs an ADR | reference |
| `2026-11-18-radio-continuous-monitoring.md` | Radio: what continuous monitoring would take — measured on vertex (the owner's 5 GHz channel gets 7 s a cycle, capped by frames; the phone is heard in about 29% of cycles while home, following use not presence), why the settings cannot fix it (frame caps, I.16), options for home/away, room and movement (router station list, BLE via ESPHome proxies, owner channels first), and two v0.97.0 page bugs | reference |
| `2026-11-13-wifi-sensing-research.md` | Wi-Fi monitor-mode sensing — literature: re-identifying devices behind random MACs, distance and position from signal strength, movement, traffic classification, incremental reclassification, rogue/deauth/clock-skew detection, UK-law open question; design rules for a sensor-generic plan | reference |
| `2026-12-09-service-review.md` | General service review after v0.195.0 — the backlog left after the fixes in `service-review-fixes` (restart, image leaks, body caps, three.js, webhook contexts, health route, focus traps): atomic run files, stale plans, Settings/Models UX, complexity hot spots, public health route, backup feature | reference |
| `2026-12-12-small-window-reserve-ab.md` | Small-window output reserve A/B on Qwen3.6 at 16k (5461 vs 3072 vs 4096, 3 samples per cell): 3072 cut every ~1,200-word answer, 4096 kept answers, reasoning and the General profile and delays the first sieve by a turn; the interceptor counts ~2.2 characters per token. Raw JSON beside it |
| `2026-12-12-stream-counter-and-short-schemas-ab.md` | Stream counter at its real size (0.22 token per byte, was 0.5) and three shorter tool schemas, A/B on Qwen3.6 at 16k (3 samples per cell): the 2,500-word stress answer completes 3/3 (was cut 3/3), reasoning and General profile (21/21) unchanged, first sieve a turn later with the shorter schemas. Raw JSON beside it |
| `2026-12-12-cloud-baseline-deepseek.md` | Cloud baseline for deepseek-v4.1-flash: 354 calls, 5.4M prompt tokens, `cached_tokens` always 0 because the parser dropped the provider's cache fields (fixed); time to first byte now logged, baseline owed after deploy | partial |
