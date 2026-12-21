package orchestrator

import (
	"fmt"
	"math"
	"sync"
	"testing"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestTokenRatios(t *testing.T) {
	t.Run("an unknown model gets the conservative default", func(t *testing.T) {
		if got := NewTokenRatios().CharsPerToken("m"); got != DefaultCharsPerToken {
			t.Errorf("got %v, want %v", got, DefaultCharsPerToken)
		}
	})
	t.Run("the first observation is adopted, later ones are blended", func(t *testing.T) {
		r := NewTokenRatios()
		r.Observe("m", 2800, 1000) // 2.8 chars per token
		if got := r.CharsPerToken("m"); got != 2.8 {
			t.Fatalf("first: got %v, want 2.8", got)
		}
		r.Observe("m", 4000, 1000) // 4.0
		if got := r.CharsPerToken("m"); !near(got, 3.4) {
			t.Errorf("blend: got %v, want 3.4", got)
		}
	})
	t.Run("nonsense observations are ignored or clamped", func(t *testing.T) {
		r := NewTokenRatios()
		r.Observe("m", 0, 100)
		r.Observe("m", 100, 0)
		r.Observe("m", -5, 10)
		if got := r.CharsPerToken("m"); got != DefaultCharsPerToken {
			t.Errorf("ignored: got %v", got)
		}
		r.Observe("low", 100, 1000) // 0.1 chars per token
		r.Observe("high", 100000, 10)
		if lo, hi := r.CharsPerToken("low"), r.CharsPerToken("high"); lo != minCharsPerToken || hi != maxCharsPerToken {
			t.Errorf("clamped: got %v and %v", lo, hi)
		}
	})
	t.Run("the number of tracked models is bounded", func(t *testing.T) {
		r := NewTokenRatios()
		for i := range maxTrackedModels + 10 {
			r.Observe(fmt.Sprintf("m%d", i), 3000, 1000)
		}
		if got := r.CharsPerToken(fmt.Sprintf("m%d", maxTrackedModels+5)); got != DefaultCharsPerToken {
			t.Errorf("a model past the cap must not be tracked, got %v", got)
		}
		r.Observe("m0", 4000, 1000) // a tracked model keeps learning
		if got := r.CharsPerToken("m0"); !near(got, 3.5) {
			t.Errorf("tracked model: got %v, want 3.5", got)
		}
	})
	t.Run("a nil store is the default and learns nothing", func(t *testing.T) {
		var r *TokenRatios
		r.Observe("m", 3000, 1000)
		if got := r.CharsPerToken("m"); got != DefaultCharsPerToken {
			t.Errorf("got %v", got)
		}
	})
	t.Run("concurrent use is safe", func(t *testing.T) {
		r := NewTokenRatios()
		var wg sync.WaitGroup
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for range 200 {
					r.Observe("m", 3000, 1000)
					_ = r.CharsPerToken("m")
				}
			}()
		}
		wg.Wait()
	})
}

func TestTokenRatios_ObservedTellsAMeasurementFromTheDefault(t *testing.T) {
	var nilStore *TokenRatios
	if _, ok := nilStore.Observed("m"); ok {
		t.Fatal("a nil store has observed nothing")
	}
	r := NewTokenRatios()
	if _, ok := r.Observed("m"); ok {
		t.Fatal("a model with no observation must not read as observed")
	}
	r.Observe("m", 3600, 1000)
	if v, ok := r.Observed("m"); !ok || v != 3.6 {
		t.Fatalf("Observed = %v, %v; want 3.6, true", v, ok)
	}
}

// ADR-0155 amendment (docs/PLANS/cross-cutting/job-run-tool-room-fit.md): the decision to stub tool schemas reads a ratio that is measured, kept across
// restarts, and frozen for a chat, so a 16k window is not judged at the pessimistic default on every chat.
func TestTokenRatios_StubRatioIsMeasuredQuantizedAndFrozenPerChat(t *testing.T) {
	r := NewTokenRatios()
	if got := r.StubRatio("chat-1", "m"); got != DefaultCharsPerToken {
		t.Fatalf("a model never measured is judged at the default: %v", got)
	}
	r.Observe("m", 3670, 1000)
	if got := r.StubRatio("chat-2", "m"); got != 3.625 {
		t.Errorf("3.67 is read down to a step of 0.125, so two chats a hair apart share one stub set: %v", got)
	}
	r.Observe("m", 4400, 1000) // the learned value moves: 4.035
	if got := r.StubRatio("chat-2", "m"); got != 3.625 {
		t.Errorf("a chat keeps the ratio it first read: %v", got)
	}
	if got := r.StubRatio("chat-3", "m"); got != 4.0 {
		t.Errorf("a new chat reads the learned value: %v", got)
	}
	if got := r.StubRatio("chat-1", "m"); got != DefaultCharsPerToken {
		t.Errorf("chat-1 froze the default before the model was measured and keeps it: %v", got)
	}
	var nilRatios *TokenRatios
	if got := nilRatios.StubRatio("c", "m"); got != DefaultCharsPerToken {
		t.Errorf("a nil store is the default: %v", got)
	}
}

func TestTokenRatios_TheFrozenChatsAreBounded(t *testing.T) {
	r := NewTokenRatios()
	r.Observe("m", 3500, 1000)
	for i := 0; i < maxFrozenChats+50; i++ {
		r.StubRatio(fmt.Sprintf("chat-%d", i), "m")
	}
	r.mu.Lock()
	n := len(r.frozen)
	r.mu.Unlock()
	if n > maxFrozenChats {
		t.Fatalf("%d frozen chats, bound %d", n, maxFrozenChats)
	}
	if got := r.StubRatio("", "m"); got != 3.5 {
		t.Errorf("a call with no chat id is not frozen and reads the current value: %v", got)
	}
}

func TestTokenRatios_RestoreKeepsOnlyPlausibleValuesAndChangesAreReported(t *testing.T) {
	r := NewTokenRatios()
	r.Restore(map[string]float64{"good": 3.6, "tiny": 0.2, "huge": 99, "nan": math.NaN(), "inf": math.Inf(1), "": 3.0})
	if v, ok := r.Observed("good"); !ok || v != 3.6 {
		t.Errorf("a stored ratio is the starting point: %v %v", v, ok)
	}
	for _, bad := range []string{"tiny", "huge", "nan", "inf", ""} {
		if _, ok := r.Observed(bad); ok {
			t.Errorf("%q must not be restored", bad)
		}
	}
	var gotModel string
	var gotRatio float64
	r.OnChange(func(model string, ratio float64) { gotModel, gotRatio = model, ratio })
	r.Observe("good", 4000, 1000)
	if gotModel != "good" || !near(gotRatio, 3.8) {
		t.Errorf("a change is reported with the blended value: %q %v", gotModel, gotRatio)
	}
}
