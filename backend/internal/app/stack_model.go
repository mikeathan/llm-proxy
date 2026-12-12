package app

import (
	"context"
	"errors"

	"llm-proxy-stacks/sdk"

	"llm-proxy/internal/core/chat"
	"llm-proxy/internal/core/llm/providers"
	"llm-proxy/internal/core/orchestrator"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/stackport"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/models"
)

// What a stack's model call asks of the model (ADR-0071): a short, plain answer and no thinking, as the memory review's call does.
// How much it may write is sized per call from the model's own window and output cap (chat.OneShotAllowance): a cloud reasoning model counts its
// thinking against the allowance, and a fixed 2000 left it no room, so the newsroom's watches failed for days; a small local window must not be given
// more than it has.
const stackModelTemperature = 0.2

// stackModelPort builds the Model port a stack with the given id is handed: the owner's configured model answers one tool-free question, while the
// module's switch is on, up to the daily limit the owner set (limit; nil means the default). Only a stack whose manifest requires PortModel is given it (checkPorts).
func (s *AppServices) stackModelPort(stackID string, enabled func() bool, limit func() int) *stackport.Model {
	return &stackport.Model{
		Stack: stackID, Enabled: enabled, Limit: limit, Ask: s.stackModelAsk,
		// The call's own time (stackport.ModelTimeout) starts after a cold local model has loaded, so the outer bound allows for that wait too.
		Timeout: models.ModelStartWaitTimeout + stackport.ModelTimeout,
		Log:     func(msg string, fields ...string) { logging.Info(msg, stringsToAny(fields)...) },
	}
}

func stringsToAny(fields []string) []any {
	out := make([]any, len(fields))
	for i, f := range fields {
		out[i] = f
	}
	return out
}

// stackModelAsk is the one-shot completion behind the port: the model the owner chose for the assistant (primary, else fallback), waited for if it is a
// local model still loading, asked once with no tools, no memory and no history, and not admitted through the run lane (it is background work and must
// not take a chat's place). It never falls back to a model the owner did not choose.
func (s *AppServices) stackModelAsk(ctx context.Context, system, user string) (stackport.ModelAnswer, error) {
	if s.clientProvider == nil || s.AppCtx == nil {
		return stackport.ModelAnswer{}, stackport.ErrNoModel
	}
	// SelectModels already gives the fallback when no primary is set, and never an arbitrary catalogue entry.
	model, _ := s.SelectModels()
	if model == "" {
		return stackport.ModelAnswer{}, stackport.ErrNoModel
	}
	// What a failed call reports too: the port logs the class of every call, and an empty answer made every failure read "cloud".
	failed := stackport.ModelAnswer{Local: s.modelIsLocal(model)}
	client, err := proxy.WaitForClient(ctx, func() (proxy.Client, error) { return s.GetClientForModel(ctx, model) }, proxy.ModelWait{
		ModelName: model, PollInterval: models.ModelStartPollInterval, Timeout: models.ModelStartWaitTimeout,
	})
	if err != nil {
		return failed, err
	}
	allowance, err := s.stackModelAllowance(model, len(system)+len(user))
	if err != nil {
		return failed, stackModelCause(model, err)
	}
	// The model has loaded: only the call itself is held to the port's own time, so a slow start cannot eat it.
	callCtx, cancel := context.WithTimeout(ctx, stackport.ModelTimeout)
	defer cancel()
	text, err := chat.Completer{Client: client, Model: model, MaxTokens: allowance, Temperature: stackModelTemperature, RejectCutOff: true, Stream: true, JSON: stackport.WantsJSONAnswer(ctx)}.Complete(callCtx, system, user)
	if err != nil {
		return failed, stackModelCause(model, err)
	}
	failed.Text = text
	return failed, nil
}

// stackModelAllowance is what the model may write for a question of promptBytes: its own output cap, as far as its window leaves room.
func (s *AppServices) stackModelAllowance(model string, promptBytes int) (int, error) {
	cfg, known := s.ModelConfig(model)
	if !known {
		return chat.OneShotAllowance(0, 0, promptBytes)
	}
	window, _ := orchestrator.ContextWindow(cfg)
	return chat.OneShotAllowance(window, orchestrator.ResolveOutputCap(cfg), promptBytes)
}

// stackModelCause names why a call failed, as one of the port's causes, and logs it for the owner: the port tells a stack only a fixed sentence, but the
// owner needs to know whether the key, the limit, the connection or the model's own answer is at fault. The provider's own words are never kept.
func stackModelCause(model string, err error) error {
	cause := stackport.ErrModelFailed
	var httpErr *proxy.LLMHTTPError
	var overflow *providers.ContextOverflowError
	var transport *proxy.TransportError
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &transport) && transport.Class == "timeout":
		cause = stackport.ErrModelSlow
	case errors.Is(err, chat.ErrOutOfRoom):
		cause = stackport.ErrModelOutOfRoom
	case errors.Is(err, chat.ErrCutOff):
		cause = stackport.ErrModelCutOff
	case errors.Is(err, chat.ErrTooLong), errors.As(err, &overflow):
		cause = stackport.ErrModelNoRoom
	case errors.As(err, &httpErr) && (httpErr.StatusCode == 401 || httpErr.StatusCode == 403):
		cause = stackport.ErrModelRefused
	case errors.As(err, &httpErr) && httpErr.StatusCode == 429:
		cause = stackport.ErrModelRateLimited
	}
	fields := []any{"model", model, "cause", cause.Error()}
	var timed *chat.TimedOutError
	if errors.As(err, &timed) {
		// What a call that ran out of time had written: a model still thinking, still writing JSON, or silent are different faults.
		fields = append(fields, "content_chars", timed.ContentChars, "reasoning_chars", timed.ReasoningChars)
	}
	logging.Warn("stack model call failed", fields...)
	return cause
}

var _ stacksdk.Model = (*stackport.Model)(nil)
