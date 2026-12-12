# Prompt cache: read it from the journal

Non-normative operator guide (roadmap `docs/PLANS/cross-cutting/core-refinement-roadmap-2026-12-11.md`, step 9). The
prompt cache is what makes a new chat cheap: the system prompt and tool list are the same on every chat, so a server
that kept them reads only the new message. A change that puts something chat-specific before the first question breaks
that without any error, so the journal is the guard.

## The line

Every model call writes one `llm call usage` line (`assistant/request_size.go`, `recordUsage`):

| Field | Meaning |
| --- | --- |
| `prompt_tokens` | the server's count of the request |
| `cached_tokens` | the part the server took from its cache (0 when the provider reports none) |
| `uncached_tokens` | `prompt_tokens - cached_tokens`: what was read again |
| `reused_pct` | `cached_tokens * 100 / prompt_tokens`, rounded down |
| `ttfb_ms` | milliseconds from sending the request to its first streamed token; 0 when the call did not stream or sent none |
| `call_ms` | milliseconds from sending the request to the end of the call |
| `new_chat` | `true` when the request has no assistant or tool message yet: the first call of a chat |

A healthy new chat on a local model has `new_chat true` and `reused_pct` of 90 or more (measured 99 after #436: 7,103 of
7,107 tokens). A cloud provider that reports no cache field shows `cached_tokens 0` always; read that as "not measured",
not as a regression (roadmap step 7).

A provider that reports no token counts at all gets an `llm call timing` line (`ttfb_ms`, `call_ms`) instead. The cache count is
read under every provider's name (`cached_tokens`, DeepSeek's `prompt_cache_hit_tokens`, OpenAI's
`prompt_tokens_details.cached_tokens`); a provider with none of them still shows 0, which means "not said". The turn record
keeps the first call's wait as `first_byte_ms`.

## Queries (the owner's user is in group `adm`)

```bash
S="<deploy time>"   # for example "2026-12-12 07:14"
# New chats and how much of their prompt was reused (one line each):
journalctl -u llm-proxy --since "$S" | grep "llm call usage" | grep "new_chat true"
# New chats that reused under half (the regression signal; expect none after a model's first load):
journalctl -u llm-proxy --since "$S" | grep "llm call usage" | grep "new_chat true" | grep -E "reused_pct ([0-9]|[1-4][0-9]) "
# Cloud: first-byte wait (milliseconds) of one model, slowest last:
journalctl -u llm-proxy --since "$S" | grep "llm call usage" | grep "model deepseek-v4.1-flash" | sed -E 's/.*ttfb_ms ([0-9]+).*/\1/' | sort -n | tail -5
# Calls that re-read more than 3,000 tokens:
journalctl -u llm-proxy --since "$S" | grep "llm call usage" | grep -E "uncached_tokens [0-9]{4,}"
```

## Reading it

- The first chat after a model starts is cold (its cache is empty): `reused_pct 0` with `new_chat true` once per model
  start is expected.
- A later new chat with low reuse means the head changed: look at what was added before the first user message
  (`prompts/system_prompt.go`, the tool order in `toolregistry`, the memory block; pitfalls and ADR-0135 name the known
  causes). `reused_pct` collapsing on a call that is not a new chat means the history was rewritten (the sieve, a cut tool
  result); the sieve's own line says so.
- The guard in the tests is `assistant/request_size_test.go` `TestRecordUsage_LogsCacheReuse` (the line's fields) and
  the prefix tests named in the roadmap (steps 1 and 2).
