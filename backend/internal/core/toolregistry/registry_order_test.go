package toolregistry

import (
	"context"
	"encoding/json"
	"testing"

	"llm-proxy/internal/core/tools"
	"llm-proxy/models"
)

// The tool list leads every request, and a model server reuses its prompt cache only up to the first byte two requests
// differ (pitfall 92). Built again from the same state, the local registry must offer the same bytes: a registration that
// followed map order would show here as a list that changes from one construction to the next.
func TestLocalToolRegistry_OffersTheSameBytesEveryTimeItIsBuilt(t *testing.T) {
	build := func() string {
		r := NewLocalToolRegistry(nil, nil, nil, tools.NewFileSystemTools(func(ctx context.Context) models.FileSystemGuardrailsConfig {
			return models.FileSystemGuardrailsConfig{}
		}), nil, nil)
		list, err := r.ListTools(context.Background())
		if err != nil {
			t.Fatalf("ListTools: %v", err)
		}
		b, err := json.Marshal(list)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		again, _ := r.ListTools(context.Background())
		if b2, _ := json.Marshal(again); string(b2) != string(b) {
			t.Fatal("two ListTools calls on one registry gave different bytes")
		}
		return string(b)
	}
	first := build()
	for i := 0; i < 30; i++ {
		if got := build(); got != first {
			t.Fatalf("construction %d offered different bytes than the first", i+2)
		}
	}
}
