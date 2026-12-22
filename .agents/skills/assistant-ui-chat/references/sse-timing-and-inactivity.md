# Assistant UI Chat Architecture — SSE Timing, Event Ordering and Inactivity

Reference for the [`assistant-ui-chat`](../SKILL.md) skill, loaded on demand. A run looks stuck, events arrive out of order, or the inactivity timer misfires.

## Inactivity Detection with `paused` Timer

The "Thinking" label (`.bubble-paused` in `ChatBubble.vue`) uses a debounced timer to detect inactivity pauses:

```typescript
function resetPauseTimer() {
  if (pauseTimer) clearTimeout(pauseTimer)
  pauseTimer = setTimeout(() => { paused.value = true }, 200)
}
```

### Key rules:

1. **Only `tool_stream` and `reasoning` events set `paused = false` and restart the timer** (`handleEvent` in `messageBuilder.ts`). `tool_call`, `tool_result` and `message` do neither, so the label stays visible while the final answer is processed.
2. **Start the timer at agent startup** by calling `builder.resetPauseTimer()` right after `sse.connect()` in `sendMessage()`. Without this, the initial waiting phase has no timer and the label never appears.
3. **Keep the threshold at 200ms**: short enough to fire before fast tool results, long enough never to fire between stream events that arrive every 10-50ms.

### Template condition

```html
<div v-if="live" class="bubble-paused" :class="{ 'bubble-paused--hidden': !(paused && !resultVisible) }">
```

The row is rendered only on the live turn. Within it, hide with `visibility: hidden`, not `v-if` or `v-show`, so its space stays reserved and the answer does not jump.

## Backend: Event Ordering

The backend must send `tool_call`/`tool_result` events BEFORE the `message` event for the same turn. In `session.go`:

```go
// CORRECT:
s.agent.processToolCalls(...)       // sends tool_call, then executes, then tool_result
s.agent.notify(EventMessage, ...)   // THEN sends the message event
```

If `EventMessage` is sent before `processToolCalls`, the frontend receives the `message` event first. `handleMessage()` treats it as the final turn and returns early. Tool call segments are never created because the turn is frozen before any tool_call events arrive.

## Frontend: SSE Connection Timing

The SSE connection must be established before the HTTP POST that starts the agent. In `sendMessage()`:

```typescript
sse.connect()                           // establish SSE first
builder.resetPauseTimer()               // start inactivity timer
// wait until sseConnected is true (set by the "ping" event), at most 5s
await AssistantService.sendMessage(...) // then send HTTP POST
```

Without this wait (it gives up after 5s and sends anyway), the HTTP handler may start executing before the SSE handler subscribes to the EventBus. All agent events go to the `recent` buffer and are replayed at once after the agent finishes — `tool_call` and `tool_result` arrive in the same SSE chunk, the browser processes them in consecutive macrotasks, and the `running` state is never painted.

The SSE "ping" event is sent AFTER the handler subscribes and before it replays recent events. Waiting for "ping" guarantees the subscriber exists before the agent starts.
