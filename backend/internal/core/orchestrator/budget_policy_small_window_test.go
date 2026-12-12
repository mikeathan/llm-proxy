package orchestrator

import (
	"testing"

	"llm-proxy/models"
)

// TestLocalBudgetPolicy_SmallWindowOutputReserve pins the output reserve on a
// small local window: a 16k window reserves smallWindowOutputReserve tokens
// (not ctx/3) so the conversation gets the rest; smaller and larger windows
// keep the ctx/3 formula, and an explicit MaxTokens always wins.
func TestLocalBudgetPolicy_SmallWindowOutputReserve(t *testing.T) {
	cases := []struct {
		name       string
		ctx        int
		maxTokens  int
		wantTokens int
	}{
		{"8k window unchanged (ctx/3 is already below the reserve)", 8192, 0, 2730},
		{"a 9k window keeps ctx/3 (below the reserve)", 9000, 0, 3000},
		{"a 13k window is capped at the reserve", 13500, 0, smallWindowOutputReserve},
		{"16k window gets the small reserve", 16384, 0, smallWindowOutputReserve},
		{"just above the small-window cutoff keeps ctx/3", 16385, 0, 16385 / 3},
		{"32k window unchanged", 32768, 0, 10922},
		{"explicit max_tokens wins on a 16k window", 16384, 4000, 4000},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b, err := (LocalBudgetPolicy{}).Derive(models.ModelConfig{MaxTokens: c.maxTokens}, ContextResolution{ServingContext: c.ctx})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if b.MaxTokens != c.wantTokens {
				t.Fatalf("max_tokens: want %d, got %d", c.wantTokens, b.MaxTokens)
			}
			wantBudget := int(float64(c.ctx-c.wantTokens) * LocalCharsPerToken)
			if b.ContextBudget != wantBudget {
				t.Fatalf("context budget: want %d, got %d", wantBudget, b.ContextBudget)
			}
		})
	}
}
