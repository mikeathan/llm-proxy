// Package lifecycle lets code inside the running server ask the whole process to stop through its normal shutdown
// path, with a chosen exit code. A handler that called os.Exit itself would skip App.Shutdown: runs would not drain,
// counters would not flush, the database would not close, and local model servers would be left running.
package lifecycle

import (
	"context"
	"sync"
)

// Exit ends a context on request and remembers the exit code the process should leave with.
type Exit struct {
	cancel context.CancelFunc
	once   sync.Once
	mu     sync.Mutex
	code   int
}

// WithExit returns a context that ends when parent ends (a signal: code 0) or when Request is called.
func WithExit(parent context.Context) (context.Context, *Exit) {
	ctx, cancel := context.WithCancel(parent)
	return ctx, &Exit{cancel: cancel}
}

// Request asks the process to shut down and then exit with code. The first request decides the code; later ones
// are ignored, so a stop asked during a restart cannot turn it into a clean stop the supervisor never relaunches.
func (e *Exit) Request(code int) {
	e.once.Do(func() {
		e.mu.Lock()
		e.code = code
		e.mu.Unlock()
		e.cancel()
	})
}

// Code is the exit code asked for, or 0 when nothing asked (the process was signalled).
func (e *Exit) Code() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.code
}
