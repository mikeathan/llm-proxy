package models

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMessageExtractReasoning_Precedence(t *testing.T) {
	// ReasoningContent wins.
	m := Message{ReasoningContent: "rc", Reasoning: "r", ReasoningDetails: []ReasoningDetail{{Text: "d"}}}
	if got := m.ExtractReasoning(); got != "rc" {
		t.Errorf("expected ReasoningContent, got %q", got)
	}

	// Reasoning string next.
	m = Message{Reasoning: "r", ReasoningDetails: []ReasoningDetail{{Text: "d"}}}
	if got := m.ExtractReasoning(); got != "r" {
		t.Errorf("expected Reasoning, got %q", got)
	}

	// ReasoningDetails joined.
	m = Message{ReasoningDetails: []ReasoningDetail{{Text: "a"}, {Text: "b"}}}
	if got := m.ExtractReasoning(); got != "a\nb" {
		t.Errorf("expected joined details, got %q", got)
	}

	// None -> empty, and never fabricates.
	m = Message{Content: "just text"}
	if got := m.ExtractReasoning(); got != "" {
		t.Errorf("expected empty, got %q", got)
	}
}

func TestMessageExtractReasoning_InlineTags(t *testing.T) {
	cases := []struct {
		content string
		want    string
	}{
		{"before <think>hidden thought</think> after", "hidden thought"},
		{"<thinking>think hard</thinking>", "think hard"},
		{"<reasoning>reason</reasoning>", "reason"},
		{"<REASONING_SCRATCHPAD>notes</REASONING_SCRATCHPAD>", "notes"},
		{"no tags here", ""},
	}
	for _, c := range cases {
		m := Message{Content: c.content}
		if got := m.ExtractReasoning(); got != c.want {
			t.Errorf("ExtractReasoning(%q) = %q, want %q", c.content, got, c.want)
		}
	}
}

func TestMessageHasSeparateReasoning(t *testing.T) {
	if (Message{Content: "x"}).HasSeparateReasoning() {
		t.Error("content-only message should report no separate reasoning")
	}
	if !(Message{ReasoningContent: "x"}).HasSeparateReasoning() {
		t.Error("reasoning_content should report separate reasoning")
	}
}

// TestChatRequest_TemperatureOmittedWhenZero pins the "0 = unset" contract: a
// zero temperature is omitted from the wire so the provider default applies.
func TestChatRequest_TemperatureOmittedWhenZero(t *testing.T) {
	raw, err := json.Marshal(ChatRequest{Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "temperature") {
		t.Errorf("zero temperature must be omitted, got %s", raw)
	}
	raw, err = json.Marshal(ChatRequest{Model: "m", Temperature: 0.1})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"temperature":0.1`) {
		t.Errorf("explicit temperature must be sent, got %s", raw)
	}
}

// llama.cpp sends token counts on a stream's final chunk as timings (prompt_n counts only the tokens it had to
// process, cache_n the ones its prompt cache held) and adds usage only when the request asks for it.
func TestChatResponseUsage_FromTimings(t *testing.T) {
	cases := []struct {
		name string
		body string
		want *TokenUsage
	}{
		{"timings only", `{"choices":[],"timings":{"cache_n":7,"prompt_n":4,"predicted_n":8}}`, &TokenUsage{PromptTokens: 11, CompletionTokens: 8, CachedTokens: 7}},
		{"usage wins", `{"choices":[],"usage":{"prompt_tokens":31,"completion_tokens":2},"timings":{"cache_n":7,"prompt_n":4,"predicted_n":8}}`, &TokenUsage{PromptTokens: 31, CompletionTokens: 2, CachedTokens: 7}},
		{"neither", `{"choices":[]}`, nil},
		{"empty timings", `{"choices":[],"timings":{"cache_n":0,"prompt_n":0}}`, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var r ChatResponse
			if err := json.Unmarshal([]byte(tc.body), &r); err != nil {
				t.Fatal(err)
			}
			got := r.ReportedUsage()
			if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
				t.Errorf("ReportedUsage() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// A cloud provider reports its prompt cache under its own name; every spelling lands in CachedTokens, so the journal's
// reuse line is not zero for a provider that does cache.
func TestTokenUsage_ReadsEveryCacheSpelling(t *testing.T) {
	cases := map[string]struct {
		body string
		want int
	}{
		"llama.cpp / our own field": {`{"prompt_tokens":100,"completion_tokens":5,"cached_tokens":90}`, 90},
		"DeepSeek hit tokens":       {`{"prompt_tokens":100,"completion_tokens":5,"prompt_cache_hit_tokens":80,"prompt_cache_miss_tokens":20}`, 80},
		"OpenAI prompt details":     {`{"prompt_tokens":100,"completion_tokens":5,"prompt_tokens_details":{"cached_tokens":64}}`, 64},
		"no cache field":            {`{"prompt_tokens":100,"completion_tokens":5}`, 0},
		"an explicit zero":          {`{"prompt_tokens":100,"prompt_cache_hit_tokens":0,"prompt_tokens_details":{"cached_tokens":0}}`, 0},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var u TokenUsage
			if err := json.Unmarshal([]byte(c.body), &u); err != nil {
				t.Fatal(err)
			}
			if u.CachedTokens != c.want || u.PromptTokens != 100 {
				t.Errorf("got prompt %d cached %d, want 100 / %d", u.PromptTokens, u.CachedTokens, c.want)
			}
		})
	}
	t.Run("it still marshals the one field", func(t *testing.T) {
		b, _ := json.Marshal(TokenUsage{PromptTokens: 10, CachedTokens: 4})
		if string(b) != `{"prompt_tokens":10,"completion_tokens":0,"cached_tokens":4}` {
			t.Errorf("marshal = %s", b)
		}
	})
}
