# Event Streaming Patterns — SSE, Observers & Lifecycle Events — Heartbeat Goroutine Cleanup

Reference for the [`event-streaming-patterns`](../SKILL.md) skill, loaded on demand. You are touching stream heartbeats or chasing a goroutine leak.

## Heartbeat Goroutine Cleanup

Stream heartbeats use `core.Heartbeat` (`internal/core/heartbeat.go`); don't hand-roll a ticker goroutine.
`computeNextResponseNonStreaming` emits `fallback_waiting` on each tick:

```go
hb := core.NewHeartbeat()
hb.Start(ctx, nonStreamHeartbeatInterval)
defer hb.Stop()
// then select on hb.C beside ctx.Done() and the result channel (see waitWithHeartbeat)
```

The goroutine exits on `ctx.Done()` or `Stop()`. Ticks are dropped, not queued, while the owner is busy.
