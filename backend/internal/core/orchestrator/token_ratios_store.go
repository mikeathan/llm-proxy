package orchestrator

import (
	"context"
	"strconv"
	"time"

	"llm-proxy/internal/platform/ledger"
	"llm-proxy/internal/platform/logging"
)

// The ledger's entity_metadata row a model's learned ratio is kept in: one entity for all models, the model's name as the key.
const (
	ratioEntityType = "token_ratio"
	ratioEntityID   = "chars_per_token"
	ratioStoreTime  = 3 * time.Second
)

// keepRatios makes the learned ratios outlive the process (docs/PLANS/cross-cutting/job-run-tool-room-fit.md): the stored ones seed ratios when the
// orchestrator is built, the one place the service starts, and each change is stored as it is learned. A store that cannot be read or written leaves the
// ratios in memory only and says so once; the default then applies, which errs towards pruning early.
func keepRatios(store *ledger.Store, ratios *TokenRatios) {
	if store == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), ratioStoreTime)
	defer cancel()
	stored, err := store.ListEntityMetadata(ctx, ratioEntityType, ratioEntityID)
	if err != nil {
		logging.Warn("learned token ratios could not be read; starting from the default", "error", err)
	}
	parsed := make(map[string]float64, len(stored))
	for model, raw := range stored {
		if v, perr := strconv.ParseFloat(string(raw), 64); perr == nil {
			parsed[model] = v
		}
	}
	ratios.Restore(parsed)
	ratios.OnChange(func(model string, ratio float64) {
		ctx, cancel := context.WithTimeout(context.Background(), ratioStoreTime)
		defer cancel()
		if err := store.SetEntityMetadata(ctx, ratioEntityType, ratioEntityID, model, []byte(strconv.FormatFloat(ratio, 'f', 4, 64))); err != nil {
			logging.Warn("learned token ratio could not be stored", "model", model, "error", err)
		}
	})
}
