package mcpclient

import (
	"context"
	"encoding/json"
	"sync"
)

// flight lets one saved read be in flight once: a script's refresh and a build over the same (server, tool, arguments) at the same moment share one
// call, so a refresh cannot stampede a server (ADR-0154). It keeps nothing after the call ends: a later ask is a new call, and there is no cache.
type flight struct {
	mu    sync.Mutex
	calls map[string]*flightCall
}

type flightCall struct {
	done chan struct{}
	raw  json.RawMessage
	why  string
	// ended says the first asker's own context ended, so the answer is that asker's cancellation, not the server's: a joiner makes the call itself.
	ended bool
}

// do runs fn for the first asker of key and gives every asker that arrives meanwhile the same answer. An asker whose own context ends first stops
// waiting with a fixed sentence; the call goes on for the rest. When the first asker's context ended, the others do not take its cancellation as
// their answer: the first of them to wake makes the call again. The key is released even if fn panics, so a later ask is never left waiting.
func (f *flight) do(ctx context.Context, key string, fn func() (json.RawMessage, string)) (json.RawMessage, string) {
	for {
		f.mu.Lock()
		if f.calls == nil {
			f.calls = map[string]*flightCall{}
		}
		c, ok := f.calls[key]
		if !ok {
			break
		}
		f.mu.Unlock()
		select {
		case <-c.done:
			if !c.ended {
				return c.raw, c.why
			}
		case <-ctx.Done():
			return nil, "the call was cancelled"
		}
	}
	c := &flightCall{done: make(chan struct{})}
	f.calls[key] = c
	f.mu.Unlock()

	defer func() {
		f.mu.Lock()
		delete(f.calls, key)
		f.mu.Unlock()
		close(c.done)
	}()
	c.ended = true // until fn returns: a panic leaves joiners to make the call themselves
	c.raw, c.why = fn()
	c.ended = ctx.Err() != nil
	return c.raw, c.why
}
