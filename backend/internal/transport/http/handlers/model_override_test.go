package handlers

import (
	"testing"

	"llm-proxy/internal/core/assistant"
	"llm-proxy/models"
)

// TestBudgetOverridesToPersist verifies Phase 3: explicit cloud values that
// differ from the derived baseline persist; derived-matching or local values do
// not.
func TestBudgetOverridesToPersist(t *testing.T) {
	cases := []struct {
		name             string
		b                modelBudgetOverride
		wantMax, wantCtx int
	}{
		{
			name: "cloud explicit differs from baseline persists both",
			b: modelBudgetOverride{
				ExplicitMaxTokens: 4096, ExplicitCtxBudget: 10000,
				DerivedMaxTokens: 8192, DerivedCtxBudget: 30000,
				WorkloadClass: models.WorkloadCloud,
			},
			wantMax: 4096, wantCtx: 10000,
		},
		{
			name: "cloud explicit matches baseline not persisted",
			b: modelBudgetOverride{
				ExplicitMaxTokens: 8192, ExplicitCtxBudget: 30000,
				DerivedMaxTokens: 8192, DerivedCtxBudget: 30000,
				WorkloadClass: models.WorkloadCloud,
			},
			wantMax: 0, wantCtx: 0,
		},
		{
			name: "cloud explicit zero not persisted",
			b: modelBudgetOverride{
				ExplicitMaxTokens: 0, ExplicitCtxBudget: 0,
				DerivedMaxTokens: 8192, DerivedCtxBudget: 30000,
				WorkloadClass: models.WorkloadCloud,
			},
			wantMax: 0, wantCtx: 0,
		},
		{
			name: "local never persists even when explicit differs",
			b: modelBudgetOverride{
				ExplicitMaxTokens: 999, ExplicitCtxBudget: 999,
				DerivedMaxTokens: 2730, DerivedCtxBudget: 21848,
				WorkloadClass: models.WorkloadLocal,
			},
			wantMax: 0, wantCtx: 0,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			gotMax, gotCtx := c.b.budgetOverridesToPersist()
			if gotMax != c.wantMax || gotCtx != c.wantCtx {
				t.Fatalf("budgetOverridesToPersist = %d/%d, want %d/%d", gotMax, gotCtx, c.wantMax, c.wantCtx)
			}
		})
	}
}

// TestWriteModelOverridesClearsStaleEntry verifies that when a model's save no
// longer carries any override, a previously-persisted entry is REMOVED so
// "unset" actually restores the provider default (nullable semantics).
func TestWriteModelOverridesClearsStaleEntry(t *testing.T) {
	cfg := models.ModelConfig{Name: "m"}
	settings := &models.UserSettings{ModelOverrides: map[string]models.ModelOverride{"m": {MaxSteps: 5}}}
	calls := 0
	updateFn := func(fn func(*models.UserSettings)) error {
		calls++
		fn(settings)
		return nil
	}
	writeModelOverrides("m", cfg, modelBudgetOverride{WorkloadClass: models.WorkloadCloud}, true, updateFn)
	if calls != 1 {
		t.Fatalf("expected 1 update call to clear the stale entry, got %d", calls)
	}
	if _, ok := settings.ModelOverrides["m"]; ok {
		t.Fatalf("stale override must be removed when no override remains, got %+v", settings.ModelOverrides)
	}
}

// TestWriteModelOverridesSkipsWriteWhenNothingToChange verifies no settings
// write happens when the model has no overrides AND no stale entry exists.
func TestWriteModelOverridesSkipsWriteWhenNothingToChange(t *testing.T) {
	cfg := models.ModelConfig{Name: "m"}
	calls := 0
	updateFn := func(fn func(*models.UserSettings)) error {
		calls++
		fn(&models.UserSettings{})
		return nil
	}
	writeModelOverrides("m", cfg, modelBudgetOverride{WorkloadClass: models.WorkloadCloud}, false, updateFn)
	if calls != 0 {
		t.Fatalf("no stale entry and no override must skip the settings write, got %d calls", calls)
	}
}

// TestWriteModelOverridesPersistsExplicitFalseReasoning verifies an explicit
// false reasoning_enabled survives the settings.yml persistence path.
func TestWriteModelOverridesPersistsExplicitFalseReasoning(t *testing.T) {
	f := false
	cfg := models.ModelConfig{Name: "m", ReasoningEnabled: &f}
	var got models.UserSettings
	updateFn := func(fn func(*models.UserSettings)) error {
		fn(&got)
		return nil
	}
	writeModelOverrides("m", cfg, modelBudgetOverride{WorkloadClass: models.WorkloadCloud}, false, updateFn)
	entry, ok := got.ModelOverrides["m"]
	if !ok {
		t.Fatal("expected override entry persisted")
	}
	if entry.ReasoningEnabled == nil || *entry.ReasoningEnabled {
		t.Fatalf("expected ReasoningEnabled=false persisted, got %+v", entry.ReasoningEnabled)
	}
}

// TestConvertProviderTiers_TemperatureDefaults pins the temperature policy: no provider tier carries a temperature.
// 0 means "unset" (the wire field is omitempty), so the provider's, or the local server's, own default applies. The
// runtime sends a temperature only when a model's own config sets one, so a non-zero tier default would only ever be a
// value the new-model form pre-fills and then persists as if it were a choice: local models all ended up at 0.1 while
// their llama-server's own default (0.6 for Qwen3.6, read from /props) was never in force.
func TestConvertProviderTiers_TemperatureDefaults(t *testing.T) {
	out := convertProviderTiers(assistant.ProviderTiers())
	if len(out) == 0 {
		t.Fatal("expected provider tiers")
	}
	for provider, d := range out {
		if d.Temperature != 0 {
			t.Errorf("%s: temperature = %v, want 0 (unset)", provider, d.Temperature)
		}
	}
}

// TestBaseAdminTuningDefaults_NoTemperature: the global agent_defaults fallback is unset too.
func TestBaseAdminTuningDefaults_NoTemperature(t *testing.T) {
	if got := baseAdminTuningDefaults().Temperature; got != 0 {
		t.Errorf("base temperature = %v, want 0 (unset)", got)
	}
}

// TestModelViewTuning_Temperature verifies the per-model view never
// fabricates a temperature: a stored 0 means "unset" (the request omits the
// field) for cloud and local alike, and an explicit value is always echoed.
func TestModelViewTuning_Temperature(t *testing.T) {
	cases := []struct {
		name string
		mc   models.ModelConfig
		want float64
	}{
		{"cloud unset stays 0", models.ModelConfig{WorkloadClass: models.WorkloadCloud}, 0},
		{"cloud explicit echoed", models.ModelConfig{WorkloadClass: models.WorkloadCloud, Temperature: 0.7}, 0.7},
		{"local unset stays 0", models.ModelConfig{WorkloadClass: models.WorkloadLocal}, 0},
		{"local explicit echoed", models.ModelConfig{WorkloadClass: models.WorkloadLocal, Temperature: 0.3}, 0.3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, _, _, got, _, _, _, _, _ := modelViewTuning(tc.mc)
			if got != tc.want {
				t.Errorf("temperature = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestModelViewTuning_ReasoningBudget verifies the view only fabricates a
// max_tokens/3 display budget for providers that actually resolve to the
// numeric think-token reasoning mode. A cloud provider wired for
// effort/object/enable_thinking must show 0 (no budget is ever sent on the
// wire), or the stored value verbatim when one is explicitly configured.
func TestModelViewTuning_ReasoningBudget(t *testing.T) {
	cases := []struct {
		name string
		mc   models.ModelConfig
		want int
	}{
		{
			"local unset gets fabricated budget",
			models.ModelConfig{WorkloadClass: models.WorkloadLocal, MaxTokens: 8192},
			assistant.DefaultReasoningBudget(8192),
		},
		{
			"cloud openai (effort mode) unset stays 0",
			models.ModelConfig{WorkloadClass: models.WorkloadCloud, Provider: models.ProviderOpenAI, MaxTokens: 8192},
			0,
		},
		{
			"cloud openrouter (object mode) unset stays 0",
			models.ModelConfig{WorkloadClass: models.WorkloadCloud, Provider: models.ProviderOpenRouter, MaxTokens: 8192},
			0,
		},
		{
			"cloud nvidia (enable_thinking mode) unset stays 0",
			models.ModelConfig{WorkloadClass: models.WorkloadCloud, Provider: models.ProviderNVIDIA, MaxTokens: 8192},
			0,
		},
		{
			"cloud explicit budget echoed verbatim",
			models.ModelConfig{WorkloadClass: models.WorkloadCloud, Provider: models.ProviderOpenAI, MaxTokens: 8192, ReasoningBudget: 500},
			500,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, _, _, _, got, _, _, _, _ := modelViewTuning(tc.mc)
			if got != tc.want {
				t.Errorf("reasoningBudget = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestExplicitTuningOnAdd verifies that on ADD a budget equal to the provider's tier default is the form's pre-filled value, not a deliberate
// edit: counting it as explicit froze a 1M-window model at 30000 (vertex 2026-12-05, deepseek-v4.1-flash). A value the owner typed still counts.
func TestExplicitTuningOnAdd(t *testing.T) {
	tier := assistant.ProviderTiers()[models.ProviderOpenCodeGo]
	cases := []struct {
		name             string
		provider         string
		maxTokens, ctx   int
		steps            int
		wantMax, wantCtx int
		wantSteps        int
	}{
		{"pre-filled tier defaults are not explicit", models.ProviderOpenCodeGo, tier.MaxTokens, tier.ContextBudget, tier.MaxSteps, 0, 0, 0},
		{"a typed context budget stays explicit", models.ProviderOpenCodeGo, tier.MaxTokens, 10000, tier.MaxSteps, 0, 10000, 0},
		{"a typed output cap stays explicit", models.ProviderOpenCodeGo, 4096, tier.ContextBudget, tier.MaxSteps, 4096, 0, 0},
		{"both typed stay explicit", models.ProviderOpenCodeGo, 4096, 10000, tier.MaxSteps, 4096, 10000, 0},
		{"a typed max_steps stays", models.ProviderOpenCodeGo, tier.MaxTokens, tier.ContextBudget, tier.MaxSteps + 7, 0, 0, tier.MaxSteps + 7},
		{"empty stays empty", models.ProviderOpenCodeGo, 0, 0, 0, 0, 0, 0},
		{"an unknown provider has no tier row, so nothing is dropped", "no-such-provider", 8192, 30000, 30, 8192, 30000, 30},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := explicitTuningOnAdd(modelFormRequest{Provider: c.provider, MaxTokens: c.maxTokens, ContextBudget: c.ctx, MaxSteps: c.steps})
			gotMax, gotCtx := got.MaxTokens, got.ContextBudget
			if got.MaxSteps != c.wantSteps {
				t.Fatalf("max_steps = %d, want %d", got.MaxSteps, c.wantSteps)
			}
			if gotMax != c.wantMax || gotCtx != c.wantCtx {
				t.Fatalf("explicitTuningOnAdd = %d/%d, want %d/%d", gotMax, gotCtx, c.wantMax, c.wantCtx)
			}
		})
	}
}

// TestAddOfACloudModelWithAPublishedWindowPersistsNoBudgetOverride is the vertex case end to end through the persistence rule: the form
// pre-fills 30000, the catalog window derives ~1M, and nothing may be saved that pins the budget back to 30000.
func TestAddOfACloudModelWithAPublishedWindowPersistsNoBudgetOverride(t *testing.T) {
	tier := assistant.ProviderTiers()[models.ProviderOpenCodeGo]
	got := explicitTuningOnAdd(modelFormRequest{Provider: models.ProviderOpenCodeGo, MaxTokens: tier.MaxTokens, ContextBudget: tier.ContextBudget})
	explicitMax, explicitCtx := got.MaxTokens, got.ContextBudget
	b := modelBudgetOverride{
		ExplicitMaxTokens: explicitMax, ExplicitCtxBudget: explicitCtx,
		DerivedMaxTokens: 16384, DerivedCtxBudget: 1040384,
		WorkloadClass: models.WorkloadCloud,
	}
	if gotMax, gotCtx := b.budgetOverridesToPersist(); gotMax != 0 || gotCtx != 0 {
		t.Fatalf("persisted %d/%d for untouched form defaults, want 0/0", gotMax, gotCtx)
	}
}
