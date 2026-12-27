package models

import (
	"encoding/json"
	"slices"
	"strings"
	"time"
)

type ChatRole string
type ToolChoice string

const (
	SystemRole    ChatRole = "system"
	UserRole      ChatRole = "user"
	AssistantRole ChatRole = "assistant"
	ToolRole      ChatRole = "tool"

	ToolChoiceAuto     ToolChoice = "auto"
	ToolChoiceRequired ToolChoice = "required"
	ToolChoiceNone     ToolChoice = "none"
)

type ResponseFormat struct {
	Type   string      `json:"type,omitempty"`
	Name   string      `json:"name,omitempty"`
	Schema interface{} `json:"schema,omitempty"`
}

// Message

type Message struct {
	Role             ChatRole          `json:"role"`
	Content          string            `json:"content"`
	ReasoningContent string            `json:"reasoning_content,omitempty"` // llama.cpp / Qwen / NVIDIA: structured reasoning field
	Reasoning        string            `json:"reasoning,omitempty"`         // openrouter / some gateways: opaque reasoning string
	ReasoningDetails []ReasoningDetail `json:"reasoning_details,omitempty"` // openrouter: structured reasoning parts
	ToolCalls        []ToolCall        `json:"tool_calls,omitempty"`
	ToolCallID       string            `json:"tool_call_id,omitempty"`
	// Error carries a terminal run failure (e.g. upstream LLM error) as a
	// persisted, assistant-role message so a reloaded session can render the
	// failure as an error segment instead of a blank turn. Never sent to the
	// model as prompt context — it is a UI/observability marker only.
	Error string `json:"error,omitempty"`
	// FinishReason is the upstream finish_reason of the generation that
	// produced this message ("stop", "length", "tool_calls", ...). It is an
	// in-memory stream signal only — never serialized to the wire, because
	// strict OpenAI-compatible providers (Mistral, Moonshot, ...) reject
	// unknown message keys when history is replayed (mirrors Hermes's
	// finish_reason stripping in chat_completion_helpers.py).
	FinishReason string `json:"-"`
	// Run records how the turn this user message started was run (model,
	// start, duration), for the chat UI. Set on the turn's user message so it
	// survives history truncation with it. Never sent to the model:
	// proxy.SanitizeHistory keeps only role, content and tool fields.
	Run *TurnRun `json:"run,omitempty"`
}

// TurnRun is the run record of one chat turn (Message.Run). Old sessions have
// none; every field is optional so a partial record still reads.
// SubagentRun is how one delegated task ran: the helper, the cloud model, how it ended, how long and the tokens the
// provider reported.
type SubagentRun struct {
	Agent            string `json:"agent"`
	Model            string `json:"model,omitempty"`
	Status           string `json:"status"`
	DurationMs       int64  `json:"duration_ms,omitempty"`
	PromptTokens     int    `json:"prompt_tokens,omitempty"`
	CompletionTokens int    `json:"completion_tokens,omitempty"`
}

// MemoryRef names one memory entry a turn created: the memory workspace it lives in, its id and its text.
type MemoryRef struct {
	Workspace string `json:"workspace"`
	ID        int64  `json:"id"`
	Text      string `json:"text"`
}

type TurnRun struct {
	Model      string    `json:"model,omitempty"`
	StartedAt  time.Time `json:"started_at,omitzero"`
	DurationMs int64     `json:"duration_ms,omitempty"`
	// Token counts as the provider reported them, summed over the turn's LLM
	// calls; absent when the provider reports none (no estimate is stored).
	// Prompt tokens re-count the context on every call of an agent loop.
	PromptTokens     int `json:"prompt_tokens,omitempty"`
	CompletionTokens int `json:"completion_tokens,omitempty"`
	// CachedTokens is the part of PromptTokens the server's prompt cache already held, when it says (llama.cpp):
	// near PromptTokens when the cache works, near zero when a rewritten history broke the prefix.
	CachedTokens int `json:"cached_tokens,omitempty"`
	// FirstByteMs is how long the turn's first model call took to send its first token, in milliseconds; absent when
	// the call did not stream. It is the wait a person feels before anything appears.
	FirstByteMs int64 `json:"first_byte_ms,omitempty"`
	// MemorySaved lists the facts saved from the user's message before the run started (an explicit "remember …").
	MemorySaved []string `json:"memory_saved,omitempty"`
	// MemoryCreated is the part of MemorySaved that made a new entry; the chat offers Undo for these only, because a fact
	// merged into an older one cannot be taken back by deleting an entry.
	MemoryCreated []MemoryRef `json:"memory_created,omitempty"`
	// Subagents are the tasks the turn delegated, one record each; their tokens are not in the counts above.
	Subagents []SubagentRun `json:"subagents,omitempty"`
	// ContextOverflows counts the times the model's server rejected a request as too large during the turn; each
	// was answered by cutting the history and trying again.
	ContextOverflows int `json:"context_overflows,omitempty"`
	// Warnings are the turn's non-fatal problems, e.g. a tool whose credential was rejected — recorded whatever the
	// model's answer says, so the operator sees them.
	Warnings []string `json:"warnings,omitempty"`
}

// ReasoningDetail models openrouter-style structured reasoning parts
// (summary / thinking / content / text). Single unmarshal, zero cost when absent.
type ReasoningDetail struct {
	Type string `json:"type,omitempty"`
	Text string `json:"text,omitempty"`
}

// Chat Request
type ChatRequest struct {
	Model                string    `json:"model"`
	Messages             []Message `json:"messages"`
	MaxTokens            int       `json:"max_tokens,omitempty"`
	Temperature          float64   `json:"temperature,omitempty"`
	ReasoningBudget      int       `json:"reasoning_budget,omitempty"`
	ThinkingBudgetTokens int       `json:"thinking_budget_tokens,omitempty"`
	// ReasoningBudgetMessage is llama.cpp's per-request wrap-up text appended to
	// the reasoning when ThinkingBudgetTokens is reached.
	ReasoningBudgetMessage string              `json:"reasoning_budget_message,omitempty"`
	ReasoningEffort        string              `json:"reasoning_effort,omitempty"`     // openai / gemini
	Reasoning              *ReasoningObject    `json:"reasoning,omitempty"`            // openrouter
	ChatTemplateKwargs     *ChatTemplateKwargs `json:"chat_template_kwargs,omitempty"` // nvidia
	Tools                  []Tool              `json:"tools,omitempty"`
	ToolChoice             ToolChoice          `json:"tool_choice,omitempty"`
	Stream                 bool                `json:"stream,omitempty"`
	ResponseFormat         *ResponseFormat     `json:"response_format,omitempty"`
	Grammar                *string             `json:"grammar,omitempty"`        // llama.cpp / TGI: GBNF grammar string
	GuidedJSON             *string             `json:"guided_json,omitempty"`    // vLLM: JSON schema for guided decoding
	GuidedGrammar          *string             `json:"guided_grammar,omitempty"` // vLLM: GBNF grammar alternative
	// ThinkingOff sends "thinking_budget_tokens": 0, which llama.cpp reads as "end the thinking at once". ThinkingBudgetTokens cannot say it: zero
	// is omitted from the wire. A chat template with no enable_thinking switch (LFM2.5) thinks whatever the template kwargs say; this ends it.
	ThinkingOff bool `json:"-"`
	// Picture is shown to the model with the last message of the user, as a data: address; "" for none, which leaves the request as it always was. A model that
	// reads no pictures refuses the request.
	Picture string `json:"-"`
}

// MarshalJSON writes the request as usual, adding the explicit zero thinking budget when ThinkingOff is set. The embedded alias carries the
// omitempty field, and the shallower pointer field of the same name wins, so nothing else changes on the wire. Do not embed ChatRequest in
// another struct that is marshalled: the method would be promoted and the outer struct's own fields dropped (nothing embeds it today).
func (r ChatRequest) MarshalJSON() ([]byte, error) {
	type plain ChatRequest
	if r.Picture != "" {
		return r.withPicture()
	}
	if !r.ThinkingOff {
		return json.Marshal(plain(r))
	}
	zero := 0
	return json.Marshal(struct {
		plain
		ThinkingBudgetTokens *int `json:"thinking_budget_tokens"`
	}{plain(r), &zero})
}

// contentPart is one part of a message that holds more than text.
type contentPart struct {
	Type     string      `json:"type"`
	Text     string      `json:"text,omitempty"`
	ImageURL *contentURL `json:"image_url,omitempty"`
}
type contentURL struct {
	URL string `json:"url"`
}

// withPicture writes the request with its picture beside the text of the last message of the user: the content of that one message is then a list of parts.
func (r ChatRequest) withPicture() ([]byte, error) {
	type plain ChatRequest
	type message Message
	messages := make([]any, len(r.Messages))
	for i, m := range r.Messages {
		messages[i] = m
	}
	for i, m := range slices.Backward(r.Messages) {
		if m.Role != UserRole {
			continue
		}
		messages[i] = struct {
			message
			Content []contentPart `json:"content"`
		}{message(m), []contentPart{{Type: "text", Text: m.Content}, {Type: "image_url", ImageURL: &contentURL{URL: r.Picture}}}}
		break
	}
	var budget *int
	if r.ThinkingOff || r.ThinkingBudgetTokens > 0 {
		tokens := r.ThinkingBudgetTokens
		if r.ThinkingOff {
			tokens = 0
		}
		budget = &tokens
	}
	return json.Marshal(struct {
		plain
		Messages             []any `json:"messages"`
		ThinkingBudgetTokens *int  `json:"thinking_budget_tokens,omitempty"`
	}{plain(r), messages, budget})
}

// ReasoningObject is the openrouter reasoning-enable payload.
type ReasoningObject struct {
	Effort    string `json:"effort,omitempty"`
	Enabled   *bool  `json:"enabled,omitempty"`
	MaxTokens int    `json:"max_tokens,omitempty"`
}

// ChatTemplateKwargs carries provider-specific chat-template overrides.
// NVIDIA NIM / Poolside use it to enable thinking via
// chat_template_kwargs.enable_thinking. The bool has no omitempty so an
// explicit false is serialized as "enable_thinking": false (a non-nil pointer) — omitting it would
// drop the disabled override and leave the provider's native default in force.
// The parent pointer is nil'd by resolvers when the kwargs must not appear.
type ChatTemplateKwargs struct {
	EnableThinking *bool `json:"enable_thinking,omitempty"`
	// PreserveThinking keeps earlier assistant turns' <think> blocks in Qwen-family templates, so the rendered prompt
	// only grows from turn to turn and llama.cpp reuses its prompt cache (set by the local client). Templates that do
	// not use it ignore it.
	PreserveThinking *bool `json:"preserve_thinking,omitempty"`
}

// HasSeparateReasoning reports whether the message carries reasoning in a
// dedicated field (not inline). OpenAI o-series/GPT-5 reasoning is opaque and
// never populates these — callers use this to decide between showing real
// reasoning vs. a neutral "working" status.
func (m Message) HasSeparateReasoning() bool {
	return m.ReasoningContent != "" || m.Reasoning != "" || len(m.ReasoningDetails) > 0
}

// extractReasoning returns the reasoning text for m following a fixed
// precedence: ReasoningContent → Reasoning → joined ReasoningDetails → inline
// <think>/<thinking>/<reasoning>/<REASONING_SCRATCHPAD> tags (only when present
// in Content). Returns "" when none. It never mutates m.Content.
func (m Message) ExtractReasoning() string {
	if m.ReasoningContent != "" {
		return m.ReasoningContent
	}
	if m.Reasoning != "" {
		return m.Reasoning
	}
	if len(m.ReasoningDetails) > 0 {
		var b strings.Builder
		for _, d := range m.ReasoningDetails {
			if d.Text != "" {
				if b.Len() > 0 {
					b.WriteString("\n")
				}
				b.WriteString(d.Text)
			}
		}
		if b.Len() > 0 {
			return b.String()
		}
	}
	if strings.Contains(m.Content, "<think") ||
		strings.Contains(m.Content, "<thinking") ||
		strings.Contains(m.Content, "<reasoning") ||
		strings.Contains(m.Content, "<REASONING_SCRATCHPAD") {
		return extractInlineReasoning(m.Content)
	}
	return ""
}

// extractInlineReasoning pulls the first inline reasoning block out of content.
// Supported tags: <think>, <thinking>, <reasoning>, <REASONING_SCRATCHPAD>.
func extractInlineReasoning(content string) string {
	pairs := []struct{ open, close string }{
		{"<think>", "</think>"},
		{"<thinking>", "</thinking>"},
		{"<reasoning>", "</reasoning>"},
		{"<REASONING_SCRATCHPAD>", "</REASONING_SCRATCHPAD>"},
	}
	best := -1
	bestPair := -1
	for i, p := range pairs {
		idx := strings.Index(content, p.open)
		if idx < 0 {
			continue
		}
		if best == -1 || idx < best {
			best = idx
			bestPair = i
		}
	}
	if bestPair < 0 {
		return ""
	}
	p := pairs[bestPair]
	tagEnd := best + len(p.open)
	closeIdx := strings.Index(content[tagEnd:], p.close)
	if closeIdx < 0 {
		// Unterminated — return remainder.
		return strings.TrimSpace(content[tagEnd:])
	}
	return strings.TrimSpace(content[tagEnd : tagEnd+closeIdx])
}

type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function FunctionCall `json:"function"`
}

type FunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type Choice struct {
	Message Message `json:"message"`
	Delta   Message `json:"delta,omitempty"`
	// FinishReason carries the chunk-level finish_reason ("stop", "length",
	// "tool_calls", ...) surfaced by the upstream on the final stream chunk
	// or a non-streaming response.
	FinishReason string `json:"finish_reason,omitempty"`
}

// Chat Response
type ChatResponse struct {
	Choices []Choice `json:"choices"`
	// Usage is the token count the provider reports: OpenAI-style APIs on a
	// trailing chunk with no choices (only when asked), non-stream responses
	// always. llama.cpp sends it on a stream only when asked; read the count
	// through ReportedUsage, which also takes its timings.
	Usage *TokenUsage `json:"usage,omitempty"`
	// Timings is llama.cpp's per-call timing block on its final stream chunk.
	Timings *Timings `json:"timings,omitempty"`
}

// TokenUsage is a provider-reported token count for one LLM call.
type TokenUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	// CachedTokens is how many of the prompt tokens the server's prompt cache already held (llama.cpp's timings
	// report it); zero when the provider says nothing, which is not the same as a cache miss.
	CachedTokens int `json:"cached_tokens,omitempty"`
}

// UnmarshalJSON reads the cached count under every name a provider uses for it: our own and llama.cpp's
// `cached_tokens`, DeepSeek's `prompt_cache_hit_tokens`, and OpenAI-style `prompt_tokens_details.cached_tokens`. The
// first one that is above zero wins; none is zero, which still means "the provider said nothing".
func (u *TokenUsage) UnmarshalJSON(b []byte) error {
	var raw struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		CachedTokens     int `json:"cached_tokens"`
		CacheHitTokens   int `json:"prompt_cache_hit_tokens"`
		PromptDetails    *struct {
			CachedTokens int `json:"cached_tokens"`
		} `json:"prompt_tokens_details"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	cached := max(raw.CachedTokens, raw.CacheHitTokens)
	if raw.PromptDetails != nil {
		cached = max(cached, raw.PromptDetails.CachedTokens)
	}
	*u = TokenUsage{PromptTokens: raw.PromptTokens, CompletionTokens: raw.CompletionTokens, CachedTokens: cached}
	return nil
}

// Timings is the part of llama.cpp's timing block that counts tokens: PromptN
// the prompt tokens it processed, CacheN the ones its prompt cache already held.
type Timings struct {
	CacheN     int `json:"cache_n"`
	PromptN    int `json:"prompt_n"`
	PredictedN int `json:"predicted_n"`
	// PredictedPerSecond is the speed the server reports for the reply it generated; zero when it does not say.
	PredictedPerSecond float64 `json:"predicted_per_second,omitempty"`
}

// ReportedUsage is the call's token count when the provider reported one: the
// usage block, else llama.cpp's timings (whose prompt count is the cached plus
// the processed tokens). Either way the cached count comes from the timings when
// they carry one. Nil when neither carries a prompt count.
func (r *ChatResponse) ReportedUsage() *TokenUsage {
	if r.Usage != nil {
		reported := *r.Usage
		if reported.CachedTokens == 0 && r.Timings != nil {
			reported.CachedTokens = r.Timings.CacheN
		}
		return &reported
	}
	if r.Timings == nil || r.Timings.CacheN+r.Timings.PromptN == 0 {
		return nil
	}
	return &TokenUsage{PromptTokens: r.Timings.CacheN + r.Timings.PromptN, CompletionTokens: r.Timings.PredictedN, CachedTokens: r.Timings.CacheN}
}

type Tool struct {
	Type     string         `json:"type"`
	Function FunctionSchema `json:"function"`
	// ReadOnly says a tool outside the built-in catalog changes nothing and is allowed without asking. It is for the agent loop, never sent to a model.
	ReadOnly bool `json:"-"`
}

type FunctionSchema struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Parameters  any    `json:"parameters,omitempty"`
}
