package persistence

import (
	"testing"
	"time"

	"llm-proxy/internal/platform/storage"
	"llm-proxy/models"
)

// LastRunOutcomes reads each automation's latest run time and error, the same values ReadState holds, and a workspace with no state.json
// has none.
func TestLastRunOutcomes_ReadsTheLatestRunOfEachAutomation(t *testing.T) {
	tmp := t.TempDir()
	m := NewWorkspaceManager(storage.NewPathResolver(tmp, tmp, tmp))
	if got, err := m.LastRunOutcomes("ws"); err != nil || len(got) != 0 {
		t.Fatalf("no state: %v, %v", got, err)
	}
	at := time.Date(2026, 12, 3, 2, 0, 0, 0, time.UTC)
	state := &models.AgentState{}
	state.AppendRun(models.AutomationRun{AutomationName: "nightly-scan", Timestamp: at.Add(-24 * time.Hour), Events: []any{"long log"}})
	state.AppendRun(models.AutomationRun{AutomationName: "nightly-scan", Timestamp: at, Error: "model did not answer", Events: []any{"long log"}})
	state.AppendRun(models.AutomationRun{AutomationName: "weather", Timestamp: at})
	if err := m.WriteState("ws", state); err != nil {
		t.Fatal(err)
	}
	got, err := m.LastRunOutcomes("ws")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["nightly-scan"].Error != "model did not answer" || !got["nightly-scan"].Timestamp.Equal(at) || got["weather"].Error != "" {
		t.Fatalf("outcomes = %+v", got)
	}
}
