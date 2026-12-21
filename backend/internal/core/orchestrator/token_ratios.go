package orchestrator

import (
	"math"
	"sync"
)

const (
	// DefaultCharsPerToken is what a model with no observation yet is assumed to cost. It sits below the measured
	// range for dense tool output (JSON search results 2.8, raw HTML 2.7 to 3.4 on Qwen3.6) and under prose (4.1), so
	// a first request errs towards pruning early; one observation corrects it.
	DefaultCharsPerToken = 3.0

	minCharsPerToken = 1.5
	maxCharsPerToken = 6.0

	// ratioBlend is the weight of the newest observation: a run's content mix changes as tool results pile up, so the
	// estimate follows the latest requests but one odd request does not swing it.
	ratioBlend = 0.5

	// maxTrackedModels bounds the store: a model name is a registry entry, so this is never reached in practice, and a
	// name past it is simply not learned.
	maxTrackedModels = 256

	// stubRatioStep is the step the ratio of a stub decision is read down to, so a learned value that moves a hair between two chats does not give them
	// different stub sets (a different tools field makes the model server read the whole prompt again: 44 s for 14k tokens on vertex).
	stubRatioStep = 0.125

	// maxFrozenChats bounds the chats that keep the ratio they first read; the oldest is forgotten first and simply reads the current value again.
	maxFrozenChats = 256
)

// TokenRatios learns, per model, how many characters of a request cost one prompt token. The server's own count of a
// request (its reported prompt tokens) is the only exact answer, and the ratio varies with the content (dense JSON and
// HTML cost more tokens per character than prose), so the agent measures it instead of assuming 4.0. A nil store is
// valid: it reports the default and learns nothing.
type TokenRatios struct {
	mu     sync.Mutex
	ratios map[string]float64
	// save is told each change so it outlives the process; nil keeps the ratios in memory only.
	save func(model string, ratio float64)
	// frozen is the ratio a chat's stub decision first read for a model (key chat, a NUL, model), oldest first in frozenOrder.
	frozen      map[string]float64
	frozenOrder []string
}

func NewTokenRatios() *TokenRatios {
	return &TokenRatios{ratios: make(map[string]float64), frozen: make(map[string]float64)}
}

// Restore seeds the ratios from what an earlier process stored. A value outside the plausible range, not a number, or for an empty model name is
// dropped: a corrupt store falls back to the default and never to a wrong window.
func (r *TokenRatios) Restore(stored map[string]float64) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for model, v := range stored {
		if model == "" || math.IsNaN(v) || math.IsInf(v, 0) || v < minCharsPerToken || v > maxCharsPerToken || len(r.ratios) >= maxTrackedModels {
			continue
		}
		r.ratios[model] = v
	}
}

// OnChange sets the function told each time a model's ratio changes (called outside the lock, with the new value).
func (r *TokenRatios) OnChange(save func(model string, ratio float64)) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.save = save
	r.mu.Unlock()
}

// StubRatio is the ratio the decision to stub tool schemas reads for a chat: the learned one (the default before any observation) read down to a
// step, and kept for the chat once read, so the set of stubs cannot flip between two messages of one chat even though the learned value moves with
// every reply. A call with no chat id is not frozen.
func (r *TokenRatios) StubRatio(chat, model string) float64 {
	if r == nil {
		return DefaultCharsPerToken
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if chat != "" {
		if v, ok := r.frozen[chat+"\x00"+model]; ok {
			return v
		}
	}
	v := DefaultCharsPerToken
	if learned, ok := r.ratios[model]; ok {
		v = max(math.Floor(learned/stubRatioStep)*stubRatioStep, minCharsPerToken)
	}
	if chat != "" {
		key := chat + "\x00" + model
		if len(r.frozenOrder) >= maxFrozenChats {
			delete(r.frozen, r.frozenOrder[0])
			r.frozenOrder = r.frozenOrder[1:]
		}
		r.frozen[key] = v
		r.frozenOrder = append(r.frozenOrder, key)
	}
	return v
}

// CharsPerToken is the model's learned ratio, or the default before any observation.
func (r *TokenRatios) CharsPerToken(model string) float64 {
	if r == nil {
		return DefaultCharsPerToken
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if v, ok := r.ratios[model]; ok {
		return v
	}
	return DefaultCharsPerToken
}

// Observed is the model's learned ratio and whether one exists: a caller that must not act on the pessimistic default (a refusal
// to start a run) needs to tell a measurement from an assumption.
func (r *TokenRatios) Observed(model string) (float64, bool) {
	if r == nil {
		return 0, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	v, ok := r.ratios[model]
	return v, ok
}

// Observe records that a request of chars characters cost promptTokens tokens. Observations without both counts are
// ignored and the result is kept inside a plausible range.
func (r *TokenRatios) Observe(model string, chars, promptTokens int) {
	if r == nil || chars <= 0 || promptTokens <= 0 {
		return
	}
	observed := min(max(float64(chars)/float64(promptTokens), minCharsPerToken), maxCharsPerToken)
	r.mu.Lock()
	prev, tracked := r.ratios[model]
	switch {
	case tracked:
		r.ratios[model] = prev*(1-ratioBlend) + observed*ratioBlend
	case len(r.ratios) < maxTrackedModels:
		r.ratios[model] = observed
	default:
		r.mu.Unlock()
		return
	}
	value, save := r.ratios[model], r.save
	r.mu.Unlock()
	if save != nil {
		save(model, value)
	}
}
