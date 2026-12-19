package models

import (
	"encoding/json"
	"strings"
	"time"
)

// AssistantSession represents a stateful conversation thread.
type AssistantSession struct {
	ID             string         `json:"id"`
	WorkspaceID    string         `json:"workspace_id"`
	ContextVersion string         `json:"context_version,omitempty"`
	Timezone       string         `json:"timezone,omitempty"`
	History        []Message      `json:"history"`
	UpdatedAt      time.Time      `json:"updated_at"`
	Metadata       map[string]any `json:"metadata,omitempty"`
	// CancelledIndices tracks every cancelled turn's user message index
	// (index into History).  Each cancel appends; the list survives reloads
	// so all cancelled turns can be marked and stripped from LLM context.
	CancelledIndices []int `json:"cancelled_indices,omitempty"`
	// Profile is the prompt profile chosen for this conversation; empty follows the workspace's.
	Profile string `json:"profile,omitempty"`
	// Memory is the memory the conversation's first run showed the model, kept so every later run sends the same bytes
	// (the model server's prompt cache is reused only up to the first byte two requests differ; pitfall 92).
	Memory *MemorySnapshot `json:"memory,omitempty"`
	// Cards are the cards the conversation's tools offered the owner (a started script build, a panel draft), kept so a browser that missed the live
	// event (a stalled or backgrounded tab) finds them when it reads the session. The newest MaxSessionCards stay.
	Cards []SessionCard `json:"cards,omitempty"`
}

// MaxSessionCards bounds Cards, so a long conversation cannot grow its record without end.
const MaxSessionCards = 20

// SessionCard is one card a tool offered: the kind and the data the stack's tool checked, never text the model wrote.
type SessionCard struct {
	Kind        string          `json:"kind"`
	Data        json.RawMessage `json:"data"`
	WorkspaceID string          `json:"workspace_id,omitempty"`
}

// MemorySnapshot is the <memory> block a chat showed its model when it began, with the facts it held. Later runs of the chat
// reuse Block as it is and tell the model, at the end of the user's message, what was saved, edited or removed since.
type MemorySnapshot struct {
	Block   string               `json:"block"`
	TakenAt time.Time            `json:"taken_at"`
	Facts   []MemorySnapshotFact `json:"facts,omitempty"`
	// Model and NotesHash say what the block was sized and written for: a run on another model, or after the operator's notes
	// changed, takes a fresh snapshot instead.
	Model     string `json:"model,omitempty"`
	NotesHash string `json:"notes_hash,omitempty"`
}

// MemorySnapshotFact is one fact the snapshot's block shows. Index facts (shown as one clipped line each) keep their text, so
// the run can tell which of them an answer drew on; hot facts are in the block in full and keep only what tells a later edit.
type MemorySnapshotFact struct {
	ID          int64  `json:"id"`
	WorkspaceID string `json:"workspace_id"`
	UpdatedAt   string `json:"updated_at"`
	Index       bool   `json:"index,omitempty"`
	Title       string `json:"title,omitempty"`
	Content     string `json:"content,omitempty"`
}

// SessionBrief provides a summary of a session for listing in the UI.
type SessionBrief struct {
	ID        string    `json:"id"`
	Snippet   string    `json:"snippet"`
	UpdatedAt time.Time `json:"updated_at"`
	// Source identifies how the session originated.  Webhook sessions carry
	// their connector platform in the value ("webhook-telegram",
	// "webhook-slack", ...) so the UI can label them; manual sessions are
	// "manual".  Derived from the session ID by SessionSource — the only place
	// that knows the ID format.
	Source string `json:"source"`
	// Failed is true when the conversation's last message is a run failure the operator has not answered since. It is read
	// from the stored history, so a reload and the list agree and nothing else records it.
	Failed bool `json:"failed,omitempty"`
}

// EndsInFailure reports whether the last message of a history is a stored run failure.
func EndsInFailure(history []Message) bool {
	return len(history) > 0 && history[len(history)-1].Error != ""
}

// SessionSourceManual is the source of a session the operator opened in the admin UI.
const SessionSourceManual = "manual"

// SessionSource derives the origin from a session ID.  It is the single source
// of truth: webhook IDs embed the connector platform type (wb_{type}_...), so
// the value is extracted from the connector rather than hardcoded per platform.
// The frontend only maps the resulting string to icons/labels and never parses
// the ID itself.
func SessionSource(id string) string {
	if !strings.HasPrefix(id, "wb_") {
		return SessionSourceManual
	}
	platform := strings.SplitN(strings.TrimPrefix(id, "wb_"), "_", 2)[0]
	if platform == "" {
		return SessionSourceManual
	}
	return "webhook-" + platform
}
