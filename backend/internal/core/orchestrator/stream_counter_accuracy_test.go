package orchestrator

import (
	"strings"
	"sync"
	"testing"
)

// feed streams text through an interceptor in token-sized deltas, as a server does, and returns the content count.
func feed(si *StreamInterceptor, text string, delta int) int {
	total := 0
	for i := 0; i < len(text); i += delta {
		end := i + delta
		if end > len(text) {
			end = len(text)
		}
		total += si.InterceptChunk(StreamChunk{Content: text[i:end]}).TokensUsed
	}
	return total
}

// Production wires a normalizer, so the production path (not the nil-normalizer one) must count prose near
// 4.5 bytes per token, not the old 2 bytes per token that cut every answer at about half its max_tokens.
func TestProductionStreamCounter_ProseIsNotDoubleCounted(t *testing.T) {
	prose := strings.Repeat("The quick brown fox jumps over the lazy dog. ", 200) // 9,000 bytes
	for _, si := range []*StreamInterceptor{New(nil).Interceptor, NewStreamInterceptor(nil, nil)} {
		got := feed(si, prose, 4) // a delta is about one token
		realTokens := len(prose) * 10 / 45
		if got < realTokens*8/10 || got > realTokens*11/10 {
			t.Fatalf("9,000 bytes of prose counted as %d tokens, want within 20%% under to 10%% over %d", got, realTokens)
		}
	}
}

// A delta of one or two bytes must not round to zero tokens: the remainder carries to the next delta.
func TestStreamCounter_SmallDeltasAreNotLost(t *testing.T) {
	prose := strings.Repeat("abcdefghij", 500)
	one := feed(New(nil).Interceptor, prose, 1)
	big := feed(New(nil).Interceptor, prose, 1000)
	if one < big-2 || one > big+2 {
		t.Fatalf("1-byte deltas counted %d, 1000-byte deltas %d: the count must not depend on delta size", one, big)
	}
}

// Fenced code costs more tokens per byte than prose, but never a token per byte.
func TestStreamCounter_CodeRatioBetweenProseAndOne(t *testing.T) {
	code := "```go\n" + strings.Repeat("x := foo(a, b) + 1\n", 300)
	got := feed(New(nil).Interceptor, code, 4)
	if got <= len(code)/5 || got >= len(code)/2 {
		t.Fatalf("%d bytes of code counted as %d tokens, want between bytes/5 and bytes/2", len(code), got)
	}
}

// The reasoning count is compensated by interceptorReasoningFactor in the assistant package: it must not move.
func TestStreamCounter_ReasoningRatioUnchanged(t *testing.T) {
	r := strings.Repeat("think ", 1000) // 6,000 bytes
	si := New(nil).Interceptor
	total := 0
	for i := 0; i < len(r); i += 6 {
		total += si.InterceptChunk(StreamChunk{ReasoningContent: r[i : i+6]}).ReasoningUsed
	}
	if total != 3000 {
		t.Fatalf("reasoning counted %d, want 3000 (0.5 per byte, as before)", total)
	}
}

// One Orchestrator serves every agent, so a stream's code-fence state and carry must be its own.
func TestStreamCounter_StreamsDoNotShareState(t *testing.T) {
	o := New(nil)
	var wg sync.WaitGroup
	counts := make([]int, 8)
	for i := range counts {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			si := o.Interceptor.ForStream()
			text := strings.Repeat("plain prose goes here. ", 400)
			if i%2 == 1 {
				text = "```\n" + strings.Repeat("code code code ", 400)
			}
			counts[i] = feed(si, text, 3)
		}(i)
	}
	wg.Wait()
	for i := 2; i < len(counts); i++ {
		if counts[i] != counts[i%2] {
			t.Fatalf("stream %d counted %d, stream %d counted %d: state leaked between streams", i, counts[i], i%2, counts[i%2])
		}
	}
}
