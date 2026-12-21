package chat

import (
	"context"

	"llm-proxy/internal/core/assistant"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/platform/logging"
)

// ExecuteResult is the typed return value from ConversationService.Execute.
type ExecuteResult struct {
	Reply          string `json:"reply"`
	ConversationID string `json:"conversation_id"`
	WorkspaceID    string `json:"workspace_id"`
	Canceled       bool   `json:"canceled,omitempty"`
}

// ExecuteRequest is one chat turn handed to the conversation service: what was asked, and the parts the turn runs with.
type ExecuteRequest struct {
	WorkspaceID    string
	ConversationID string
	Message        string
	ContextVersion string
	Timezone       string
	// Agent runs this turn under that profile and leaves the conversation's own as it was (a turn command); ""
	// runs the conversation's profile.
	Agent string
	// ToolHint is a tool the model's copy of the message is told to use (the capabilities menu line the owner picked); see toolHintFor.
	ToolHint string
	// Job is the job a slash command named for this message (Request.Job); jobFor combines it with the hinted tool.
	Job          string
	ExcludeTools []string
	Log          logging.Logger
	Provider     assistant.ToolProvider
	Client       proxy.Client
	Engine       assistant.Engine
	Events       assistant.EventPublisher
	Recorder     assistant.EventRecorder // nil: the turn is not recorded
	// Held means Hold already saved Message as the conversation's last message, so Execute does not add it again.
	Held bool
	// Answered is called once the answer is saved and its end published, before the next steps are asked for (ADR-0095), so the turn
	// no longer reads as running while it waits for them; nil when nobody tracks the turn.
	Answered func()
}

// ConversationService encapsulates the stateful agent turn execution.
// The chat service (core/chat) admits the turn and calls Execute; the HTTP handler only decodes and encodes.
type ConversationService interface {
	// Hold saves the turn's message before the turn waits for the run lane or a loading model, so the conversation is
	// listed while it waits and a Stop during the wait does not lose it.
	Hold(req ExecuteRequest) error
	// Drop ends a held turn that never reached Execute: a cancel marks its message stopped, any other cause is saved
	// under it as the turn's error.
	Drop(req ExecuteRequest, cause error)
	Execute(ctx context.Context, req ExecuteRequest) (ExecuteResult, error)
}
