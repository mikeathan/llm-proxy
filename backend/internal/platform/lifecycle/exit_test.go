package lifecycle

import (
	"context"
	"sync"
	"testing"
)

func TestExit_RequestCancelsContextAndKeepsCode(t *testing.T) {
	ctx, exit := WithExit(context.Background())
	if exit.Code() != 0 {
		t.Fatalf("no request yet: code = %d, want 0", exit.Code())
	}
	exit.Request(75)
	select {
	case <-ctx.Done():
	default:
		t.Fatal("a request must cancel the context so the server shuts down")
	}
	if exit.Code() != 75 {
		t.Fatalf("code = %d, want 75", exit.Code())
	}
}

// The first request decides the code: a stop asked after a restart must not turn the restart into a stop.
func TestExit_FirstRequestWins(t *testing.T) {
	_, exit := WithExit(context.Background())
	exit.Request(75)
	exit.Request(0)
	if exit.Code() != 75 {
		t.Fatalf("code = %d, want the first request's 75", exit.Code())
	}
}

// A signal ends the parent context: the app shuts down with code 0, as it always did on SIGTERM.
func TestExit_ParentCancelLeavesCodeZero(t *testing.T) {
	parent, cancel := context.WithCancel(context.Background())
	ctx, exit := WithExit(parent)
	cancel()
	<-ctx.Done()
	if exit.Code() != 0 {
		t.Fatalf("code = %d, want 0 on a signal", exit.Code())
	}
}

func TestExit_ConcurrentRequestsAreSafe(t *testing.T) {
	_, exit := WithExit(context.Background())
	var wg sync.WaitGroup
	for i := 1; i <= 8; i++ {
		wg.Add(1)
		go func(code int) { defer wg.Done(); exit.Request(code) }(i)
	}
	wg.Wait()
	if c := exit.Code(); c < 1 || c > 8 {
		t.Fatalf("code = %d, want one of the requested codes", c)
	}
}
