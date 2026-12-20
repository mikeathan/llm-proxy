package mcpclient

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

// An asker that joins a call in flight must not get the first asker's cancellation as its own answer: when the first one gives up, the joiner
// makes the call itself.
func TestFlight_AJoinerSurvivesTheFirstAskersCancellation(t *testing.T) {
	var f flight
	started, release := make(chan struct{}), make(chan struct{})
	first, cancelFirst := context.WithCancel(context.Background())
	firstDone := make(chan struct{})
	go func() {
		defer close(firstDone)
		f.do(first, "k", func() (json.RawMessage, string) {
			close(started)
			<-release
			return nil, "the call was cancelled"
		})
	}()
	<-started
	type out struct {
		raw json.RawMessage
		why string
	}
	got := make(chan out, 1)
	go func() {
		raw, why := f.do(context.Background(), "k", func() (json.RawMessage, string) { return json.RawMessage(`{"ok":true}`), "" })
		got <- out{raw, why}
	}()
	time.Sleep(20 * time.Millisecond) // let the joiner wait on the first call
	cancelFirst()
	close(release)
	<-firstDone
	select {
	case o := <-got:
		if o.why != "" || string(o.raw) != `{"ok":true}` {
			t.Fatalf("the joiner makes its own call: %q %q", o.raw, o.why)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the joiner never got an answer")
	}
}

// A call that panics must not leave its key held: the next ask for the same read is a new call, not a wait that never ends.
func TestFlight_APanicDoesNotWedgeTheKey(t *testing.T) {
	var f flight
	func() {
		defer func() { _ = recover() }()
		f.do(context.Background(), "k", func() (json.RawMessage, string) { panic("boom") })
	}()
	done := make(chan string, 1)
	go func() {
		_, why := f.do(context.Background(), "k", func() (json.RawMessage, string) { return nil, "second" })
		done <- why
	}()
	select {
	case why := <-done:
		if why != "second" {
			t.Fatalf("%q", why)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the key stayed held after a panic")
	}
}
