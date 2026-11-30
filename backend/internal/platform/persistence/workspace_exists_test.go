package persistence

import (
	"os"
	"testing"

	"llm-proxy/internal/platform/storage"
)

// A workspace exists when it has a directory, and asking never creates one.
func TestWorkspaceExists_ReadsOnly(t *testing.T) {
	tmp := t.TempDir()
	resolver := storage.NewPathResolver(tmp, tmp, tmp)
	mgr := NewWorkspaceManager(resolver)
	if mgr.WorkspaceExists("ghost") {
		t.Fatal("an unknown workspace must not exist")
	}
	if _, err := os.Stat(resolver.WorkspaceDir("ghost")); err == nil {
		t.Fatal("asking created the directory")
	}
	if err := os.MkdirAll(resolver.WorkspaceDir("real"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !mgr.WorkspaceExists("real") {
		t.Fatal("a workspace with a directory must exist")
	}
}
