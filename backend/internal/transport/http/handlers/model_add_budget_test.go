package handlers_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"llm-proxy/internal/testing/mocks"
	"llm-proxy/models"
)

// addModelAndReadOverride runs a real add through AdminAddModelHandler and returns what it saved under model_overrides for name.
func addModelAndReadOverride(t *testing.T, body, name string, workload models.WorkloadClass, catalogContext int) models.ModelOverride {
	t.Helper()
	dir := t.TempDir()
	modelPath := filepath.Join(dir, "alpha.gguf")
	if err := os.WriteFile(modelPath, []byte("ok"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	settings := models.UserSettings{}
	manager := &mocks.MockManager{
		ClassifyModelFunc: func(models.ModelConfig) models.WorkloadClass { return workload },
		ListProviderModelsFunc: func(ctx context.Context, provider, apiKeyName string) ([]models.ProviderModelInfo, error) {
			return []models.ProviderModelInfo{{ID: name, ContextLength: catalogContext}}, nil
		},
		AddModelFunc: func(models.ModelConfig) error { return nil },
	}
	admin := &mocks.MockAdminService{
		ResolveModelPathFunc: func(string, string) string { return modelPath },
		PersistModelFunc:     func(models.ModelConfig) error { return nil },
		GetSettingsFunc:      func() models.UserSettings { return settings },
		UpdateSettingsFunc: func(fn func(*models.UserSettings)) error {
			fn(&settings)
			return nil
		},
	}
	handler := newModelHandlers(manager, admin)
	handler.ProbeLauncher = func(func()) {}
	req := httptest.NewRequest(http.MethodPost, "/admin/api/models", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	handler.AdminAddModelHandler(rr, req)
	if rr.Code != http.StatusOK && rr.Code != http.StatusCreated {
		t.Fatalf("add status = %d: %s", rr.Code, rr.Body.String())
	}
	return settings.ModelOverrides[name]
}

// The add form is pre-filled with the provider's tier defaults (30000 / 8192 for opencode-go). Saving the form untouched must not pin a model
// with a published 1M window to 30000 (vertex 2026-12-05: the sieve then pruned a 33K-char history and told the model the window was full).
func TestAdminAddModelHandler_UntouchedCloudDefaultsAreNotSavedAsAnOverride(t *testing.T) {
	body := `{"name":"deepseek-x","provider":"opencode-go","model_id":"deepseek-x","max_steps":30,"context_budget":30000,"max_tokens":8192}`
	got := addModelAndReadOverride(t, body, "deepseek-x", models.WorkloadCloud, 1048576)
	if got.ContextBudget != 0 || got.MaxTokens != 0 {
		t.Fatalf("saved override budget %d / max_tokens %d for untouched form defaults, want none", got.ContextBudget, got.MaxTokens)
	}
	if got.MaxSteps != 0 {
		t.Fatalf("max_steps = %d: the pre-filled tier default is not an override, the model follows the tier", got.MaxSteps)
	}
}

// A value the owner typed on the add form is still a deliberate choice and is kept.
func TestAdminAddModelHandler_TypedCloudBudgetIsSaved(t *testing.T) {
	body := `{"name":"deepseek-x","provider":"opencode-go","model_id":"deepseek-x","max_steps":45,"context_budget":10000,"max_tokens":4096}`
	got := addModelAndReadOverride(t, body, "deepseek-x", models.WorkloadCloud, 1048576)
	if got.MaxSteps != 45 {
		t.Fatalf("a typed max_steps = %d, want 45", got.MaxSteps)
	}
	if got.ContextBudget != 10000 || got.MaxTokens != 4096 {
		t.Fatalf("saved override budget %d / max_tokens %d, want 10000 / 4096", got.ContextBudget, got.MaxTokens)
	}
}

// A local add never saves a budget: its budget is derived from the serving window.
func TestAdminAddModelHandler_LocalAddSavesNoBudgetOverride(t *testing.T) {
	body := `{"name":"alpha","filename":"alpha.gguf","provider":"local","port":9001,"max_steps":25,"context_budget":8000,"max_tokens":2048}`
	got := addModelAndReadOverride(t, body, "alpha", models.WorkloadLocal, 0)
	if got.ContextBudget != 0 || got.MaxTokens != 0 {
		t.Fatalf("local add saved budget %d / max_tokens %d, want none", got.ContextBudget, got.MaxTokens)
	}
}
