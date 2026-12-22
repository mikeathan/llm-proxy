# Session Lifecycle Events — Publishing Helper and Frontend Handling

Reference for the [`lifecycle-events`](../SKILL.md) skill, loaded on demand. You are emitting a lifecycle event or handling one in the frontend.

## Publishing Helper

`chat.PublishSessionLifecycle(events, workspaceID, conversationID, snippet, phase)` in
`backend/internal/core/chat/conversation_helpers.go` publishes a lifecycle event to the workspace event bus, on the
assistant channel, so the frontend can update the conversation sidebar. It does nothing when `workspaceID` or
`conversationID` is empty.

## Frontend Handling

In `useAssistantSSE.ts`, every `lifecycle` event is passed to the `onSessionUpdate` callback, and still goes to `onEvent` and the live events list like other events.

The callback in `useAssistant.ts` updates `sessions.value`:
- `session_started` — adds a new entry with `running: true` or updates existing entry
- `session_progress` — updates the snippet on the existing entry
- `session_completed` — sets `running: false`

```typescript
function applySessionUpdate(p: SessionLifecyclePayload) {
  const cid = p.conversation_id
  if (!cid) return
  const idx = sessions.value.findIndex(s => s.id === cid)
  // ... update logic
}
```
