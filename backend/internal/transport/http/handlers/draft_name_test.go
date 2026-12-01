package handlers

import (
	"testing"

	"llm-proxy/internal/core/capabilities"
	"llm-proxy/models"
)

// A draft's name is the automation's id and its task file: whatever draft_setup accepts the create route's own check (validateAutomation,
// the one CreateAutomation runs) must accept, or Save fails after the owner clicked, possibly after writing a file.
func TestDraftNameRuleMatchesTheCreateRoute(t *testing.T) {
	offers := []capabilities.Offer{{Name: models.ToolNetworkScan, Available: true}}
	ok := func(models.TriggerConfig) error { return nil }
	h := &DispatcherHandlers{}
	long64 := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	for _, name := range []string{"a", "nightly-scan", "Scan_1", "x-", "a b", "a/b", "../x", "scan.md", "", "é", models.HeartbeatAutomationName, long64, long64 + "a"} {
		_, err := capabilities.NewDraft(offers, ok, capabilities.DraftRequest{Name: name, Task: "t", TriggerType: "manual", Tools: []string{models.ToolNetworkScan}})
		route := h.validateAutomation(&models.Automation{Name: name, TaskFile: name + ".md"}) == nil
		if accepted := err == nil; accepted != route {
			t.Errorf("name %q: draft accepts it = %v, create route accepts it = %v", name, accepted, route)
		}
	}
}
