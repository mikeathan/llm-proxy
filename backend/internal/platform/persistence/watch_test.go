package persistence

import (
	"testing"

	"llm-proxy/internal/platform/storage"
)

func TestWatchHash_RoundTripsAndStartsEmpty(t *testing.T) {
	tmp := t.TempDir()
	m := NewWorkspaceManager(storage.NewPathResolver(tmp, tmp, tmp))
	if h, err := m.ReadWatchHash("ws", "news"); err != nil || h != "" {
		t.Fatalf("first read = %q, %v", h, err)
	}
	if err := m.WriteWatchHash("ws", "news", "abc"); err != nil {
		t.Fatal(err)
	}
	if h, _ := m.ReadWatchHash("ws", "news"); h != "abc" {
		t.Errorf("read = %q", h)
	}
	if h, _ := m.ReadWatchHash("ws", "other"); h != "" {
		t.Errorf("another automation has its own baseline: %q", h)
	}
}
