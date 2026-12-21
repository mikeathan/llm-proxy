package handlers

import (
	"fmt"
	"net/http"

	"llm-proxy/internal/core/commands"
	"llm-proxy/models"
)

// unknownCommandReply refuses a command word that does not exist; the text stays in the box to be corrected.
const unknownCommandReply = "There is no /%s command. Type / to see the commands; a new chat is the New button."

// CommandHandlers serves the slash commands to the web chat: the list for its
// menu, a live preview of what the text typed so far would do, and running one.
type CommandHandlers struct {
	registry *commands.Registry
	// ownerZone returns the owner's configured IANA zone, or "" when unset.
	ownerZone func() string
}

func NewCommandHandlers(registry *commands.Registry, ownerZone func() string) *CommandHandlers {
	return &CommandHandlers{registry: registry, ownerZone: ownerZone}
}

type commandRequest struct {
	Message  string `json:"message"`
	Timezone string `json:"timezone"`
	// WorkspaceID is the chat's workspace, where /run starts an automation.
	WorkspaceID string `json:"workspace_id"`
}

type commandRunResponse struct {
	Handled bool   `json:"handled"`
	Reply   string `json:"reply,omitempty"`
	// Failed is true when the command was refused; Reply then says why.
	Failed bool `json:"failed,omitempty"`
	// Turn is set by a turn command (/research, /agent): the chat sends Turn.Message with these run choices, for
	// this message only, after showing Reply when there is one.
	Turn *commands.TurnSpec `json:"turn,omitempty"`
	// JobOff is set by /exit: the chat stops sending the job it was in.
	JobOff bool `json:"job_off,omitempty"`
	// Automation names the automation a command started (/run); its result is on the Automations page.
	Automation string `json:"automation,omitempty"`
}

type commandPreviewResponse struct {
	Matched bool `json:"matched"`
	commands.Preview
}

func (h *CommandHandlers) env(r commandRequest) commands.Env {
	owner := ""
	if h.ownerZone != nil {
		owner = h.ownerZone()
	}
	return commands.Env{Zone: models.ChatZone(owner, r.Timezone), WorkspaceID: r.WorkspaceID}
}

// List handles GET /admin/api/commands.
func (h *CommandHandlers) List(w http.ResponseWriter, _ *http.Request) {
	respondJSON(w, map[string]any{"commands": h.registry.List()})
}

// Run handles POST /admin/api/commands/run. handled is false for text that is not
// a command, which the chat then sends to the assistant as usual; a turn command
// answers with the turn to send instead. A command word that does not exist
// ("/new") is refused here, so it is never sent to the model as a message.
func (h *CommandHandlers) Run(w http.ResponseWriter, r *http.Request) {
	var req commandRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	if name, unknown := h.registry.Unknown(req.Message); unknown {
		respondJSON(w, commandRunResponse{Handled: true, Failed: true, Reply: fmt.Sprintf(unknownCommandReply, name)})
		return
	}
	reply, handled := h.registry.Execute(r.Context(), req.Message, h.env(req))
	respondJSON(w, commandRunResponse{Handled: handled, Reply: reply.Text, Failed: reply.Failed, Turn: reply.Turn, Automation: reply.Automation, JobOff: reply.JobOff})
}

// Preview handles POST /admin/api/commands/preview.
func (h *CommandHandlers) Preview(w http.ResponseWriter, r *http.Request) {
	var req commandRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	p, matched := h.registry.Preview(r.Context(), req.Message, h.env(req))
	respondJSON(w, commandPreviewResponse{Matched: matched, Preview: p})
}
