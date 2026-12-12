package toolregistry

import "testing"

// The registry hands deps.Persistence to the guardrail engine. With no storage that is a nil *WorkspaceManager, which
// must read as "no storage" inside the engine, not as a live store that panics on the first write.
func TestTheGuardrailEngineBuiltWithoutStorageRefusesToRememberInsteadOfPanicking(t *testing.T) {
	appCtx := &mockAppContextWithDirs{workspacesDir: t.TempDir()}
	_, _, engine := InitializeAgentStack(appCtx, NewStackTools(), AgentStackDeps{})

	if err := engine.PersistOverride("ws1", "filesystem", "write_file", "{}"); err == nil {
		t.Fatal("expected an error: there is no storage to remember into")
	}
}
