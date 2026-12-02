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
)

// Completer asks a model one non-streaming, tool-free question: the memory review, the timeline summary and the next steps after a
// chat. MaxTokens and Temperature are the caller's.
type Completer struct {
	Client      proxy.Client
	Model       string
	MaxTokens   int
	Temperature float64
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
		return "", errNoAnswer
	}
	return content, nil
}
