package providers

import (
	"strings"
	"testing"
)

// An error answer is kept in the error a caller sees and in the logs: a provider that sends a huge body must not make
// the service hold all of it.
func TestReadErrorBody_StopsAtTheLimit(t *testing.T) {
	got := ReadErrorBody(strings.NewReader(strings.Repeat("x", MaxErrorBody+100)))
	if len(got) != MaxErrorBody {
		t.Fatalf("read %d bytes, want %d", len(got), MaxErrorBody)
	}
}

func TestReadErrorBody_KeepsASmallBodyWhole(t *testing.T) {
	if got := string(ReadErrorBody(strings.NewReader(`{"error":"bad key"}`))); got != `{"error":"bad key"}` {
		t.Fatalf("got %q", got)
	}
}
