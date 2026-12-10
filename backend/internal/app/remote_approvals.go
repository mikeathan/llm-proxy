package app

import (
	"context"

	assistantPkg "llm-proxy/internal/core/assistant"
	"llm-proxy/internal/core/assistant/guardrails"
	"llm-proxy/internal/core/remoteapprovals"
	"llm-proxy/internal/transport/http/handlers"
	"llm-proxy/models"
)

// AttachRemoteApprovals starts the service that asks the owner on a phone about a blocked tool call (SPEC-006, SPEC-009).
// It watches the event bus beside the other observers and ends with ctx (Constitution II.2/II.14). It is called once, when the
// dispatcher (which owns the bus) exists; without a connector registry or a decision store it does nothing, and the web prompt
// is then the only way to answer. The same service takes the button presses in the webhook handler (buildHandlers).
func (s *AppServices) AttachRemoteApprovals(ctx context.Context, bus interface {
	AddTap(func(string, assistantPkg.AgentEvent))
}) {
	comm := communicationTools(s.ToolProvider())
	if comm == nil || bus == nil || s.guardrailDecisionStore == nil {
		return
	}
	svc := remoteapprovals.New(remoteapprovals.Deps{
		Connectors: comm,
		Config:     func() map[string]models.ConnectorConfig { return s.AppCtx.GetRegistry().Communication.Connectors },
		Store:      s.guardrailDecisionStore,
		Engine:     func() *guardrails.GuardrailEngine { return s.guardrailEngine },
		Logger:     s.Logger(),
	})
	s.remoteApprovals = svc
	bus.AddTap(svc.Observe)
	go svc.Run(ctx)
}

// buttonPresses is the service as the webhook handler's button-press port, or a nil interface when there is none: a nil
// *Service stored in the interface would not compare equal to nil, and the handler's "not wired" check would miss it.
func (s *AppServices) buttonPresses() handlers.ButtonPresses {
	if s.remoteApprovals == nil {
		return nil
	}
	return s.remoteApprovals
}
