package chat

// Request is one chat message and how to run it. The web chat and every connector build one and give it to Service.Run.
type Request struct {
	WorkspaceID    string   `json:"workspace_id"`
	ConversationID string   `json:"conversation_id"`
	ContextVersion string   `json:"context_version,omitempty"`
	Message        string   `json:"message"`
	Timezone       string   `json:"timezone,omitempty"`
	ExcludeTools   []string `json:"exclude_tools,omitempty"`
	// Model is a registry model chosen for this message; empty runs the primary.
	Model string `json:"model,omitempty"`
	// Profile is the prompt profile chosen for this message, which the conversation then keeps; empty keeps the
	// conversation's own or the workspace's.
	Profile string `json:"profile,omitempty"`
	// Agent is a profile for this message only (a turn command such as /research): the turn runs under it and the
	// conversation keeps its own. It outranks Profile for the turn; empty runs the conversation's profile.
	Agent string `json:"agent,omitempty"`
	// UseHelpers asks the assistant to hand the independent parts of this message to helpers (sub-agents).
	UseHelpers bool `json:"use_helpers,omitempty"`
	// UseScene is the composer's 3D scene switch: this message teaches the model the scene extras (ADR-0129).
	UseScene bool `json:"use_scene,omitempty"`
	// ToolHint is the tool of the capabilities-menu line the owner picked and sent unedited. The model's copy of the message is told to use
	// it, only when this chat is offered it; the stored message is unchanged.
	ToolHint string `json:"tool_hint,omitempty"`
	// Job is what this message is for, from a slash command (/script, /panel, /create) the owner is in: the run's tool set travels whole for that job and
	// the other tools as stubs (ADR-0157). An unknown value is ignored; a capabilities-menu pick of a drafting tool gives its job when none is sent.
	Job string `json:"job,omitempty"`
}
