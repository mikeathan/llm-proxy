package app

import (
	"context"
	"testing"

	"llm-proxy/models"
)

// Without the host watch the tool must fail, never answer as if the computer were quiet.
func TestHostCheckTool_WithoutTheHostWatchIsAnErrorNotAQuietComputer(t *testing.T) {
	var s AppServices
	if _, err := s.hostCheck(context.Background()); err == nil {
		t.Error("a missing host watch must be an error")
	}
}

func TestHostCheckTool_IsAReadOnlyToolOfTheFindingsCategory(t *testing.T) {
	if got := models.CategoryOf(models.ToolHostCheck); got != models.CategoryNetFindings {
		t.Errorf("category = %q, want %q (profiles that read findings get it, the unattended auditor does not)", got, models.CategoryNetFindings)
	}
	if models.EffectOf(models.ToolHostCheck) != models.EffectReadOnly {
		t.Error("host_check changes nothing, so it is read-only")
	}
}
