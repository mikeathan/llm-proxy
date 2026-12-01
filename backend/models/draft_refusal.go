package models

import "time"

// DraftRefusal counts how often a draft_setup request was refused for one reason, with the last time. It is the evidence of what the
// owner keeps asking for that the assistant cannot yet set up. It holds a kind and a tool's name, never a word of the request.
type DraftRefusal struct {
	// Tool is the tool the refusal was about ("other" for a name not shaped like a tool); empty for a refusal about the schedule, the
	// name or a missing part.
	Tool  string    `json:"tool,omitempty"`
	Kind  string    `json:"kind"`
	Count int       `json:"count"`
	Last  time.Time `json:"last"`
}
