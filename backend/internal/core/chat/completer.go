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
	// Stream asks for the answer as a stream and joins it. A cloud gateway sends no response headers until a non-streamed answer is whole, and its
	// header timeout (45 s) cuts off a reasoning model that thinks longer; a stream sends them at once. A stream that ends with no finish reason was
	// broken off, so it is ErrCutOff whatever RejectCutOff says: its text is not whole.
	Stream bool
	// JSON asks a local server to constrain the answer to JSON (response_format json_object): a caller that parses the answer gets one or none, and a
	// small model that would write an explanation first, or think for minutes, answers in seconds. Not sent to a cloud model.
	JSON bool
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
		// Also end any thinking the template ignores the switch for (LFM2.5 reasoned for the whole allowance with enable_thinking false).
		req.ThinkingOff = true
		if c.JSON {
			req.ResponseFormat = &proxy.ResponseFormat{Type: "json_object"}
		}
	}
	content, finish, err := c.ask(ctx, req)
	if err != nil {
		return "", err
	}
	if c.Stream && finish == "" {
		return "", ErrCutOff
	}
	if strings.TrimSpace(content) == "" {
		if finish == "length" {
			return "", ErrOutOfRoom
		}
		return "", errNoAnswer
	}
	if c.RejectCutOff && finish == "length" {
		return "", ErrCutOff
	}
	return content, nil
}

// ask sends the question, whole or streamed, and returns the answer's text and its finish reason ("" when a stream ended without one).
func (c Completer) ask(ctx context.Context, req proxy.ChatRequest) (content, finish string, err error) {
	if c.Stream {
		ch, err := c.Client.Stream(ctx, req)
		if err != nil {
			return "", "", err
		}
		var b strings.Builder
		for chunk := range ch {
			if len(chunk.Choices) == 0 {
				continue
			}
			b.WriteString(chunk.Choices[0].Delta.Content)
			if f := chunk.Choices[0].FinishReason; f != "" {
				finish = f
			}
		}
		// A stream cut off by the caller's deadline or cancel closes quietly with part of the text; the caller's own error is the cause.
		if err := ctx.Err(); err != nil {
			return "", "", err
		}
		return b.String(), finish, nil
	}
	resp, err := c.Client.Chat(ctx, req)
	if err != nil {
		return "", "", err
	}
	if len(resp.Choices) == 0 {
		return "", "", errNoChoices
	}
	return resp.Choices[0].Message.Content, resp.Choices[0].FinishReason, nil
}
