package tools

import (
	"strings"
	"sync"
	"testing"
)

// Patterns cannot recognise a password the owner chose: it has no prefix and no label. A connector registers the value
// it holds, so a failing login that echoes it never reaches a recording, a log or an answer.
func TestRedactForRecording_MasksARegisteredSecretWithNoShape(t *testing.T) {
	const pw = "plain-words-here-qpzv"
	RegisterExactSecret("connector:test-a", pw)
	t.Cleanup(func() { UnregisterExactSecret("connector:test-a") })

	got := RedactForRecording("535 5.7.8 bad credentials for " + pw + " ok")
	if strings.Contains(got, pw) {
		t.Fatalf("registered secret survived: %q", got)
	}
	if !strings.Contains(got, redactedMarker) {
		t.Fatalf("no marker in %q", got)
	}
}

func TestRedactExact_ReplacingAnOwnersSecretForgetsTheOldValue(t *testing.T) {
	RegisterExactSecret("connector:test-b", "first-value-1234")
	RegisterExactSecret("connector:test-b", "second-value-5678")
	t.Cleanup(func() { UnregisterExactSecret("connector:test-b") })

	if got := RedactExact("first-value-1234 second-value-5678"); got != "first-value-1234 "+redactedMarker {
		t.Fatalf("got %q", got)
	}
}

func TestRedactExact_ShortOrEmptyValuesAreNeverRegistered(t *testing.T) {
	RegisterExactSecret("connector:test-c", "")
	RegisterExactSecret("connector:test-d", "abc")
	t.Cleanup(func() { UnregisterExactSecret("connector:test-c"); UnregisterExactSecret("connector:test-d") })

	in := "abc is in every abcdef word"
	if got := RedactExact(in); got != in {
		t.Fatalf("a short value scrubbed text: %q", got)
	}
}

func TestRedactExact_UnregisterStopsScrubbing(t *testing.T) {
	RegisterExactSecret("connector:test-e", "gone-after-removal-9")
	UnregisterExactSecret("connector:test-e")
	if got := RedactExact("gone-after-removal-9"); got != "gone-after-removal-9" {
		t.Fatalf("still scrubbed: %q", got)
	}
}

func TestRedactExact_ConcurrentUse(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				RegisterExactSecret("connector:race", "race-secret-value-"+strings.Repeat("x", j%5))
				_ = RedactForRecording("some race-secret-value-xx text with a password is Hunter2Secret!")
				UnregisterExactSecret("connector:race")
			}
		}()
	}
	wg.Wait()
}

func TestPruneExactSecrets_DropsOwnersNotKept(t *testing.T) {
	RegisterExactSecret("connector:keep", "keep-this-value-1")
	RegisterExactSecret("connector:gone", "gone-this-value-2")
	RegisterExactSecret("other:stay", "other-owner-value-3")
	t.Cleanup(func() { PruneExactSecrets("connector:", nil); UnregisterExactSecret("other:stay") })

	PruneExactSecrets("connector:", map[string]bool{"connector:keep": true})

	if got := RedactExact("gone-this-value-2"); got != "gone-this-value-2" {
		t.Fatalf("removed connector still scrubbed: %q", got)
	}
	if got := RedactExact("keep-this-value-1 other-owner-value-3"); got != redactedMarker+" "+redactedMarker {
		t.Fatalf("kept entries lost: %q", got)
	}
}

// A secret that contains another must be scrubbed whole whatever the map order.
func TestRedactExact_LongestValueFirst(t *testing.T) {
	RegisterExactSecret("connector:long", "password-12345678-tail")
	RegisterExactSecret("connector:short", "password-12345678")
	t.Cleanup(func() { UnregisterExactSecret("connector:long"); UnregisterExactSecret("connector:short") })
	for i := 0; i < 50; i++ {
		if got := RedactExact("x password-12345678-tail y"); got != "x "+redactedMarker+" y" {
			t.Fatalf("run %d: %q", i, got)
		}
	}
}
