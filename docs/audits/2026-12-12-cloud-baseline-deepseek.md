---
subsystem: orchestrator
tags: [cloud, prompt-cache, ttfb, baseline]
result: inconclusive
status: reference
last_reviewed: 2026-12-12
date: 2026-12-12
---

# Cloud baseline: deepseek-v4.1-flash, prompt cache and time to first byte (2026-12-12)

Roadmap step 7 (`docs/PLANS/cross-cutting/core-refinement-roadmap-2026-12-11.md`). Question: is the cloud prompt cache
working, and how long does a cloud call wait before its first token?

## Baseline from the vertex journal (before this change; verified)

Source: `journalctl -u llm-proxy --since 2026-12-01`, every `llm call usage` line for `deepseek-v4.1-flash`
(2026-12-01 06:49 to 2026-12-10 19:45).

| Measure | Value |
| --- | --- |
| Calls | 354 (busiest days: 12-04 96, 12-05 116) |
| Prompt tokens, total | 5,404,704 |
| Prompt tokens per call | median 13,002, p90 20,774, max 44,862 |
| Completion tokens, total | 239,306 (median 326 per call, p90 1,507) |
| `cached_tokens` | **0 on every call** |
| Time to first byte | **not recorded** (no field existed) |

Prompt tokens are 23 times the completion tokens: this workload is almost all re-read prompt.

## Finding: the cache field was dropped, not absent (code-verified; provider side unverified)

`models.TokenUsage` read only `cached_tokens` (llama.cpp's name). The cloud providers' own names were thrown away when the
response was decoded: DeepSeek's `prompt_cache_hit_tokens` and OpenAI-style `prompt_tokens_details.cached_tokens`. So
"`cached_tokens` always 0" never meant the provider has no cache. Fixed in this change (`TokenUsage.UnmarshalJSON`, tested
in `models/llm_messages_test.go`).

**Not verified:** that deepseek-v4.1-flash's responses carry either field. I did not call the provider; the raw bytes are
not recorded. The check is the first cloud `llm call usage` line after deploy: `cached_tokens` above 0 means it did.

## Upper bound on what a working cache would save (estimate, an assumption-laden one)

Consecutive calls less than 5 minutes apart (300 of 354) share the head of their prompts. Counting 90% of the smaller of
each pair as reusable gives about **76% of the 5.4M prompt tokens** (the true figure depends on the provider's cache
window and on whether our prefix is byte-stable between calls, which #436 and #440 made true for new chats on the local
path; the cloud path was not measured). This is a ceiling on reuse, not a measured one.

## What is built to measure it

`llm call usage` now carries `ttfb_ms` (first streamed token, from when the request left), `call_ms` (whole call),
`uncached_tokens`, `reused_pct`, `new_chat`; a provider that reports no tokens gets an `llm call timing` line instead. The
turn record (`TurnRun.first_byte_ms`) keeps the turn's first call's wait. Queries: `docs/guides/prompt-cache-journal-checks.md`.

## Measured after the v0.208.4 deploy (2026-12-12 13:30 to 13:45, one owner chat of 12 calls; n is small, p90 provisional)

| Quantity | Value |
| --- | --- |
| `cached_tokens` read from DeepSeek | yes: 0 on the chat's first two calls, then 10,752 to 12,928 (field is read) |
| `reused_pct` on follow-up calls (10) | 87 to 97, median 95 |
| New-chat first call | 10,970 prompt tokens, 0 cached, `ttfb_ms` 2,260 |
| `ttfb_ms`, all 12 calls | median 1,225 · p90 2,260 · min 923 · max 2,590 |
| `ttfb_ms`, 10 cached follow-ups | 923 to 1,505 (cold first calls 2,260 and 2,590) |

The cache shortens the wait: cached follow-ups are about half the cold calls. A second new chat on DeepSeek was not run,
so cross-chat reuse of the head on the cloud is not measured (the second call of the same chat was also 0 cached).

## Still owed

1. A larger sample (a day of cloud use) before the p90 is a baseline.
2. A second new DeepSeek chat, to see whether the head is reused across chats.
