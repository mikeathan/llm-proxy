# Session Lifecycle Events — Webhook Flow

Reference for the [`lifecycle-events`](../SKILL.md) skill, loaded on demand. You are working on webhook-started sessions.

## Webhook Flow

When a Telegram (or other connector) webhook triggers the agent, the flow is:

1. Webhook receives message → `handleAgentMessage` persists it to disk, then returns immediately (200 OK to Telegram)
2. Agent runs in a background goroutine via `chat.Service.Run` (the same call the HTTP chat handler makes)
3. Lifecycle events (`session_started`, `session_progress`, `session_completed`) are published to the workspace EventBus
4. Frontend SSE receives them → sidebar shows `running: true`, auto-selects the new session
5. When the agent finishes, `replyToChat` sends the reply via the connector's `Send()` method (the canonical reply path)
6. If cancelled via the cancel button (or a subsequent request), the context is cancelled and the agent stops

The `notify_user` tool is excluded from the agent in webhook context via the guardrail-derived tool schema (`DisabledToolNames` → `communication.enabled: false` manifest **default**, resolved at the agent's `resolveToolProvider` narrow waist), so with the default policy the model cannot call it. This prevents double-sends — the single reply path through `replyToChat` is the only mechanism. ⚠️ The exclusion is policy-conditional: if an operator enables Communication guardrails (or grants an override), `notify_user` is advertised to webhook sessions too, so the double-send guard no longer holds — the webhook channel has no structural `notify_user` exclusion anymore.

**Key files:**
- `chat.Service.Run` in `core/chat/service.go` — registers/unregisters the workspace's turn in its `running` map (the web handler and the webhook both call it)
- `handleAgentMessage` / `runAgentReply` in `webhook_handlers.go` — async agent execution
- `replyToChat` in `webhook_handlers.go` — sends via connector's `Send()` method
- `toolpolicy/tool_availability.go` — wraps `ToolProvider` to exclude tools per context / guardrail policy
