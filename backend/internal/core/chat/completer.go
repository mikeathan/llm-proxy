package chat

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"llm-proxy/internal/core/assistant/reasoning"
	"llm-proxy/internal/core/llm/providers"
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
	// ErrBrokenOff is a streamed answer whose connection closed before the model said it was done. It is an ErrCutOff too: its text is not whole.
	ErrBrokenOff = fmt.Errorf("%w: the connection closed", ErrCutOff)
	// ErrStopped is an answer its watcher ended; the watcher's own error is wrapped with it. The model did nothing wrong that a log must report.
	ErrStopped = errors.New("the answer was ended by its reader")
)

// UnfinishedError is an answer that did not end by itself: it ran out of time or tokens, was cancelled, lost its connection or was ended by its watcher.
// It unwraps to why. Answer is what had been written, for a caller that can use a part of it that is whole, and never for a log; ReasoningChars counts
// the thinking, which tells a runaway of thinking from a runaway of the answer.
type UnfinishedError struct {
	Err            error
	Answer         string
	ReasoningChars int
}

func (e *UnfinishedError) Error() string { return e.Err.Error() }
func (e *UnfinishedError) Unwrap() error { return e.Err }

// watchStep is how much a watched answer grows between two looks at it: a look reads the whole answer, so not every chunk is worth one.
const watchStep = 1024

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
	// broken off, so it is ErrBrokenOff whatever RejectCutOff says: its text is not whole.
	Stream bool
	// JSON asks a local server to constrain the answer to JSON (response_format json_object): a caller that parses the answer gets one or none, and a
	// small model that would write an explanation first, or think for minutes, answers in seconds. Not sent to a cloud model.
	JSON bool
	// Progress, when set on a streamed call, is told after each chunk how many characters have been written as thinking and as answer (counts only, never
	// the text), so a caller can show that a slow model is working.
	Progress func(reasoning, answer int)
	// Watch, when set on a streamed call, is shown the answer so far each time it has grown by about a kilobyte. An error it returns stops the model and
	// ends the call with an UnfinishedError that wraps it: a model that never stops is caught by what it writes, not by the clock.
	Watch func(answer string) error
	// Used, when set, is told once per call what it took, as the provider counted it. A call whose provider said nothing, which one that was ended early mostly
	// is, tells nothing.
	Used func(proxy.TokenUsage)
	// MaxThinking ends a streamed call that has thought for so many characters and answered nothing, as one that spent its allowance thinking (ErrOutOfRoom);
	// 0 for no limit but the allowance.
	MaxThinking int
	// Picture is shown to the model with the question, as a data: address; "" for none.
	Picture string
}

// Complete returns the model's answer. An empty answer is an error: a thinking model can spend the whole allowance reasoning.
func (c Completer) Complete(ctx context.Context, system, user string) (string, error) {
	req := proxy.ChatRequest{
		Model:       c.Model,
		Messages:    []proxy.Message{{Role: proxy.SystemRole, Content: system}, {Role: proxy.UserRole, Content: user}},
		MaxTokens:   c.MaxTokens,
		Temperature: c.Temperature,
		Picture:     c.Picture,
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
	got, err := c.askWithin(ctx, req)
	if err != nil {
		return "", err
	}
	empty := strings.TrimSpace(got.content) == ""
	switch {
	case c.Stream && got.finish == "":
		return "", got.unfinished(ErrBrokenOff)
	case empty && got.finish == finishLength:
		return "", got.unfinished(ErrOutOfRoom)
	case empty:
		return "", errNoAnswer
	case c.RejectCutOff && got.finish == finishLength:
		return "", got.unfinished(ErrCutOff)
	}
	return got.content, nil
}

// finishLength is the finish reason of an answer that stopped on the token limit.
const finishLength = "length"

// reply is what came back: the answer's text, its finish reason ("" when a stream ended without one) and how much was thought.
type reply struct {
	content, finish string
	reasoning       int
}

func (r reply) unfinished(why error) error {
	return &UnfinishedError{Err: why, Answer: r.content, ReasoningChars: r.reasoning}
}

// askWithin asks, and asks once more when the provider refused the limit: it refuses a request for more than its model may write before it writes anything,
// and says how much it takes.
func (c Completer) askWithin(ctx context.Context, req proxy.ChatRequest) (reply, error) {
	got, err := c.ask(ctx, req)
	var refused *providers.OutputCapError
	if errors.As(err, &refused) && refused.Available >= AllowanceFloor && refused.Available < req.MaxTokens {
		req.MaxTokens = refused.Available
		return c.ask(ctx, req)
	}
	return got, err
}

// ask sends the question, whole or streamed.
func (c Completer) ask(ctx context.Context, req proxy.ChatRequest) (reply, error) {
	if c.Stream {
		return c.stream(ctx, req)
	}
	resp, err := c.Client.Chat(ctx, req)
	if err != nil {
		return reply{}, err
	}
	c.tellUsed(resp.ReportedUsage())
	if len(resp.Choices) == 0 {
		return reply{}, errNoChoices
	}
	return reply{content: resp.Choices[0].Message.Content, finish: resp.Choices[0].FinishReason}, nil
}

// tellUsed passes on what the provider counted, when it counted anything.
func (c Completer) tellUsed(u *proxy.TokenUsage) {
	if c.Used != nil && u != nil && u.PromptTokens+u.CompletionTokens > 0 {
		c.Used(*u)
	}
}

// enough says why a streamed call is to end now, nil when it may go on. watched is how long the answer was when the watcher last saw it.
func (c Completer) enough(got reply, answer *strings.Builder, watched *int) error {
	if c.MaxThinking > 0 && got.reasoning > c.MaxThinking && answer.Len() == 0 {
		return ErrOutOfRoom
	}
	if c.Watch == nil || got.finish != "" || answer.Len()-*watched < watchStep {
		return nil
	}
	*watched = answer.Len()
	if why := c.Watch(answer.String()); why != nil {
		return fmt.Errorf("%w: %w", ErrStopped, why)
	}
	return nil
}

// stream joins a streamed answer, and stops the model when the watcher has seen enough.
func (c Completer) stream(ctx context.Context, req proxy.ChatRequest) (reply, error) {
	callCtx, stop := context.WithCancel(ctx)
	defer stop() // ends the client's stream, which selects on the context, when this returns before the model is done
	ch, err := c.Client.Stream(callCtx, req)
	if err != nil {
		return reply{}, err
	}
	var b strings.Builder
	var got reply
	watched := 0
	var used *proxy.TokenUsage
	defer func() { c.tellUsed(used) }()
	for chunk := range ch {
		// Before the choices: many providers send the count in a last chunk that has none.
		if u := chunk.ReportedUsage(); u != nil {
			used = u
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		b.WriteString(chunk.Choices[0].Delta.Content)
		got.reasoning += len(chunk.Choices[0].Delta.ExtractReasoning())
		if c.Progress != nil {
			c.Progress(got.reasoning, b.Len())
		}
		if f := chunk.Choices[0].FinishReason; f != "" {
			got.finish = f
		}
		if why := c.enough(got, &b, &watched); why != nil {
			got.content = b.String()
			return reply{}, got.unfinished(why)
		}
	}
	got.content = b.String()
	// A stream cut off by the caller's deadline or cancel closes quietly with part of the text; the caller's own error is the cause.
	if err := ctx.Err(); err != nil && got.finish == "" {
		return reply{}, got.unfinished(err)
	}
	return got, nil
}
