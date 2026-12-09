package chat

import (
	"context"
	"errors"
	"strings"

	"llm-proxy/internal/core/assistant/reasoning"
	"llm-proxy/internal/core/proxy"
)

// Errors of a one-shot completion.
var (
	errNoChoices = errors.New("the model returned no choices")
	errNoAnswer  = errors.New("the model returned no answer")
	// ErrOutOfRoom is an empty answer whose generation stopped on the token limit: the model spent its whole allowance thinking.
	ErrOutOfRoom = errors.New("the model used its whole allowance thinking and wrote no answer")
	// ErrCutOff is an answer that stopped on the token limit part-way: its text is not whole, so it is not returned.
	ErrCutOff = errors.New("the answer was cut off at the model's limit")
)

// Completer asks a model one non-streaming, tool-free question: the memory review, the timeline summary and the next steps after a
// chat. MaxTokens and Temperature are the caller's.
type Completer struct {
	Client      proxy.Client
	Model       string
	MaxTokens   int
	Temperature float64
	// RejectCutOff fails an answer that stopped on the token limit (ErrCutOff) instead of returning its text, for a caller that needs a whole answer.
	RejectCutOff bool
}

// Complete returns the model's answer. An empty answer is an error: a thinking model can spend the whole allowance reasoning.
func (c Completer) Complete(ctx context.Context, system, user string) (string, error) {
	req := proxy.ChatRequest{
		Model:       c.Model,
		Messages:    []proxy.Message{{Role: proxy.SystemRole, Content: system}, {Role: proxy.UserRole, Content: user}},
		MaxTokens:   c.MaxTokens,
		Temperature: c.Temperature,
	}
	// A one-shot question needs no thinking; a local thinking model would spend the whole allowance on it and answer nothing.
	if c.Client.ReasoningField() == proxy.ReasoningFieldThinkTokens {
		reasoning.DisableThinking(&req)
	}
	resp, err := c.Client.Chat(ctx, req)
	if err != nil {
		return "", err
	}
	if len(resp.Choices) == 0 {
		return "", errNoChoices
	}
	content := resp.Choices[0].Message.Content
	if strings.TrimSpace(content) == "" {
		if resp.Choices[0].FinishReason == "length" {
			return "", ErrOutOfRoom
		}
		return "", errNoAnswer
	}
	if c.RejectCutOff && resp.Choices[0].FinishReason == "length" {
		return "", ErrCutOff
	}
	return content, nil
}
