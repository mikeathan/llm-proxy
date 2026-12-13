package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"llm-proxy/internal/core/assistant"
	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/automation"
	"llm-proxy/internal/core/chat"
	"llm-proxy/models"
)

const (
	automationDraftMaxTokens   = 2048
	automationDraftTemperature = 0.2

	msgDraftNothing    = "This chat has no finished tool work to automate."
	msgDraftLastFailed = "The last turn of this chat failed, so it is not a reliable model of the job. Run it again first."
	msgDraftFailed     = "The model could not draft the task file. Try again."
	draftFileSuffix    = ".md"
)

// automationDraftResponse is a draft only: nothing is written. The UI shows it in the automation form and saves it through the
// existing file and automation calls.
type automationDraftResponse struct {
	Name             string              `json:"name"`
	TaskFilePath     string              `json:"task_file_path"`
	TaskContent      string              `json:"task_content"`
	AllowedTools     []string            `json:"allowed_tools"`
	NetworkGrant     models.NetworkScope `json:"network_grant"`
	SuggestedTrigger string              `json:"suggested_trigger"`
	// SuggestedValue is the folder pattern of a suggested file trigger; empty for the others.
	SuggestedValue string   `json:"suggested_value,omitempty"`
	Warnings       []string `json:"warnings"`
}

// DraftAutomation turns a saved chat into an automation draft: the trace and the least-privilege defaults are computed by the
// program, one model call writes the task file text. It writes no file and no config.
func (h *AssistantMessageHandler) DraftAutomation(w http.ResponseWriter, r *http.Request) {
	vals, ok := requirePathParamsMsg(w, r, "workspace and session are required", "workspace", "session")
	if !ok {
		return
	}
	workspaceID, sessionID := vals[0], vals[1]
	session, err := h.persistence.ReadSession(workspaceID, sessionID)
	if err != nil {
		h.logger.Error("automation draft: failed to read session", "workspace", workspaceID, "session", sessionID, "error", err)
		writeJSONError(w, http.StatusInternalServerError, "failed to read session")
		return
	}
	if session == nil {
		writeJSONError(w, http.StatusNotFound, "session not found")
		return
	}
	trace := automation.ExtractChatTrace(session.History, assistant.IsAgentControlMessage)
	if len(trace.Calls) == 0 || len(trace.Goals) == 0 {
		writeJSONError(w, http.StatusUnprocessableEntity, msgDraftNothing)
		return
	}
	if trace.LastTurnFailed {
		writeJSONError(w, http.StatusUnprocessableEntity, msgDraftLastFailed)
		return
	}
	content, status, msg := h.draftTaskFile(r, workspaceID, trace)
	if status != 0 {
		writeJSONError(w, status, msg)
		return
	}
	defaults := automation.DraftDefaults(trace, trace.Goals[0], h.automationNames(workspaceID))
	suggestion := automation.SuggestTrigger(trace.Goals)
	respondJSON(w, automationDraftResponse{
		Name:             defaults.Name,
		TaskFilePath:     defaults.Name + draftFileSuffix,
		TaskContent:      content,
		AllowedTools:     defaults.AllowedTools,
		NetworkGrant:     defaults.NetworkGrant,
		SuggestedTrigger: suggestion.Kind,
		SuggestedValue:   suggestion.Value,
		Warnings:         draftWarnings(trace),
	})
}

// draftTaskFile makes the one model call; a non-zero status is the HTTP error to send.
func (h *AssistantMessageHandler) draftTaskFile(r *http.Request, workspaceID string, trace automation.ChatTrace) (string, int, string) {
	ctx, cancel := context.WithTimeout(r.Context(), h.reviewTimeoutOrDefault())
	defer cancel()
	ctx, client, model, release, err := h.turns.Lease(ctx, workspaceID)
	if err != nil {
		if errors.Is(err, chat.ErrNotAdmitted) {
			return "", http.StatusServiceUnavailable, msgReviewBusy
		}
		h.logger.Warn("automation draft: no model client", "model", model, "error", err)
		return "", http.StatusBadGateway, msgDraftFailed
	}
	defer release()
	text, err := chat.Completer{Client: client, Model: model, MaxTokens: automationDraftMaxTokens, Temperature: automationDraftTemperature}.Complete(ctx, prompts.AutomationDraftPrompt, traceText(trace))
	if err != nil {
		h.logger.Warn("automation draft failed", "workspace", workspaceID, "error", err)
		return "", http.StatusBadGateway, msgDraftFailed
	}
	return strings.TrimSpace(text), 0, ""
}

func (h *AssistantMessageHandler) automationNames(workspaceID string) []string {
	cfg, err := h.svc.Persistence().ReadConfig(workspaceID)
	if err != nil || cfg == nil {
		return nil
	}
	names := make([]string, 0, len(cfg.Automations))
	for _, a := range cfg.Automations {
		names = append(names, a.Name)
	}
	return names
}

func draftWarnings(trace automation.ChatTrace) []string {
	var warnings []string
	for _, tool := range trace.FailedTools {
		warnings = append(warnings, fmt.Sprintf("The chat used %s and it failed at least once; check that step.", tool))
	}
	return warnings
}

// traceText is the user part of the drafting call: the redacted trace as JSON, so the model reads data and not instructions.
func traceText(trace automation.ChatTrace) string {
	b, _ := json.Marshal(trace)
	return string(b)
}

const msgGoalNothing = "This chat has nothing to start a goal from."

// goalDraftResponse is what a chat gives a new goal: the owner's own first words as the outcome and the chat's workspace. It
// carries no tool list or network grant: a goal is run with the workspace's unattended grants (SPEC-011 2.12), so a chat's
// narrower list has nowhere to go, and the success check is left for the owner, who is the only one who knows it.
type goalDraftResponse struct {
	Workspace string `json:"workspace"`
	Outcome   string `json:"outcome"`
}

// DraftGoal turns a saved chat into the start of a goal. It reads the chat without a model and writes nothing; the Reminders page
// opens its new-goal form with the draft and the owner starts the goal there.
func (h *AssistantMessageHandler) DraftGoal(w http.ResponseWriter, r *http.Request) {
	vals, ok := requirePathParamsMsg(w, r, "workspace and session are required", "workspace", "session")
	if !ok {
		return
	}
	workspaceID, sessionID := vals[0], vals[1]
	session, err := h.persistence.ReadSession(workspaceID, sessionID)
	if err != nil {
		h.logger.Error("goal draft: failed to read session", "workspace", workspaceID, "session", sessionID, "error", err)
		writeJSONError(w, http.StatusInternalServerError, "failed to read session")
		return
	}
	if session == nil {
		writeJSONError(w, http.StatusNotFound, "session not found")
		return
	}
	trace := automation.ExtractChatTrace(session.History, assistant.IsAgentControlMessage)
	if len(trace.Goals) == 0 {
		writeJSONError(w, http.StatusUnprocessableEntity, msgGoalNothing)
		return
	}
	respondJSON(w, goalDraftResponse{Workspace: workspaceID, Outcome: trace.Goals[0]})
}
