package app

import (
	"slices"
	"testing"

	"llm-proxy/internal/core/assistant/profile"
	"llm-proxy/internal/core/capabilities"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/models"
)

// A tool the workspace's guardrails switch off is not available to an automation, so a draft naming it is refused; a fix the registry
// already gave is kept, and a tool nothing switched off is left alone.
func TestMarkGuardrailOff_MarksOnlyTheSwitchedOffTools(t *testing.T) {
	offers := []capabilities.Offer{
		{Name: models.ToolNetworkScan, Available: true},
		{Name: models.ToolHostCheck, Available: false, Fix: "own chat only"},
		{Name: models.ToolFileRead, Available: true},
	}
	got := markGuardrailOff(offers, []string{models.ToolNetworkScan, models.ToolHostCheck}, func(string) string { return guardrailOffFix })
	if got[0].Available || got[0].Fix != guardrailOffFix {
		t.Errorf("a guardrail-off tool is unavailable with where the switch is: %+v", got[0])
	}
	if got[1].Fix != "own chat only" {
		t.Errorf("the registry's own fix is kept: %+v", got[1])
	}
	if !got[2].Available {
		t.Errorf("a tool nothing switched off stays available: %+v", got[2])
	}
}

// The panel follows the agent profile the chat runs with: a profile's hidden tools are excluded, and no id or an unknown id hides none.
func TestProfileExclusions_FollowTheSelectedProfile(t *testing.T) {
	catalog, err := profile.NewCatalog("", logging.NewNopLogger())
	if err != nil {
		t.Fatal(err)
	}
	s := &AppServices{profiles: catalog}
	general, ok := catalog.Get("general")
	if !ok {
		t.Fatal("the general profile is missing")
	}
	if got := s.profileExclusions("general"); !slices.Equal(got, general.ExcludedTools()) {
		t.Errorf("general: %v, want %v", got, general.ExcludedTools())
	}
	if s.profileExclusions("") != nil || s.profileExclusions("no-such-profile") != nil || (&AppServices{}).profileExclusions("general") != nil {
		t.Error("no id, an unknown id and no catalog hide nothing")
	}
}
