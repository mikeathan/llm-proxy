package proxy

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	"llm-proxy/models"
)

// quickRetrySleep stands in for the real wait: it still gives way to a context that ends, but lasts at most a millisecond.
func quickRetrySleep(ctx context.Context, d time.Duration) error {
	return sleepCtx(ctx, min(d, time.Millisecond))
}

// The retries this package tests would otherwise be 30 seconds of sleeping. What the waits are is checked below, and a
// test about a real wait asks for it with useRealRetrySleep.
func TestMain(m *testing.M) {
	retrySleep = quickRetrySleep
	os.Exit(m.Run())
}

func useRealRetrySleep(t *testing.T) {
	t.Helper()
	retrySleep = sleepCtx
	t.Cleanup(func() { retrySleep = quickRetrySleep })
}

// recordRetrySleep returns the waits that are asked for from here on, without waiting.
func recordRetrySleep(t *testing.T) *[]time.Duration {
	t.Helper()
	var waits []time.Duration
	retrySleep = func(ctx context.Context, d time.Duration) error {
		waits = append(waits, d)
		return ctx.Err()
	}
	t.Cleanup(func() { retrySleep = quickRetrySleep })
	return &waits
}

// answersThenOK builds a client whose upstream gives each answer once and then succeeds.
func answersThenOK(answers ...*http.Response) Client {
	calls := 0
	return NewLLMClient("http://example.test", "m", &http.Client{Transport: roundTripperFunc(func(*http.Request) (*http.Response, error) {
		calls++
		if calls <= len(answers) {
			return answers[calls-1], nil
		}
		return newTestResponse(http.StatusOK, `{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`), nil
	})}, nil)
}

// A failing upstream is given about 0.8 s and then about 1.6 s, never the same moment for every caller.
func TestRetryWaits_GrowBetweenAttempts(t *testing.T) {
	waits := recordRetrySleep(t)
	client := answersThenOK(newTestResponse(http.StatusServiceUnavailable, "busy"), newTestResponse(http.StatusServiceUnavailable, "busy"))
	if _, err := client.Chat(context.Background(), ChatRequest{Model: "m"}); err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if len(*waits) != 2 {
		t.Fatalf("waits = %v, want one before each of the two retries", *waits)
	}
	for i, base := range []time.Duration{800 * time.Millisecond, 1600 * time.Millisecond} {
		if got := (*waits)[i]; got < base*9/10 || got > base*11/10 {
			t.Errorf("wait %d = %v, want %v give or take a tenth", i+1, got, base)
		}
	}
}

// A model in use is re-checked when the proxy says so, and a model that is starting at the poll interval.
func TestRetryWaits_FollowTheUpstreamAnswer(t *testing.T) {
	busy := newTestResponse(http.StatusTooManyRequests, `{"status":"busy","model":"m","message":"busy"}`)
	busy.Header.Set(inboundStatusHeader, models.ModelStatusBusy)
	busy.Header.Set("Retry-After", "7")
	waits := recordRetrySleep(t)
	client := answersThenOK(busy, newTestResponse(http.StatusAccepted, `{"status":"starting"}`))
	if _, err := client.Chat(context.Background(), ChatRequest{Model: "m"}); err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if len(*waits) != 2 || (*waits)[0] != 7*time.Second || (*waits)[1] != models.ModelStartPollInterval {
		t.Errorf("waits = %v, want 7s for the busy model and %v for the starting one", *waits, models.ModelStartPollInterval)
	}
}
