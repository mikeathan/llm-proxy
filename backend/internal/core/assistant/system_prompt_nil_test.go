package assistant

import (
	"testing"

	"llm-proxy/internal/core/assistant/profile"
	"llm-proxy/internal/platform/persistence"
)

// A run whose service has no storage (a nil *WorkspaceManager) must still get a system prompt: a typed nil pointer
// in the interface parameter does not read as nil there and would panic on the first read.
func TestTaskFilesOfANilManagerIsNoStorageAtAll(t *testing.T) {
	var pm *persistence.WorkspaceManager
	got := TaskFilesOf(pm)
	if got != nil {
		t.Fatalf("a nil manager must become a nil reader, got %T", got)
	}
	if prompt := BuildSystemPrompt(got, "ws1", profile.Profile{}, false); prompt == "" {
		t.Fatal("the prompt must still be built without a task file")
	}
}
