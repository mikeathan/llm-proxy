package models

// How long a token is, about, where nobody has counted: prose and thinking, and markup or script, which is denser (3.1 bytes a token measured on a widget).
const (
	BytesPerToken     = 4
	CodeBytesPerToken = 3
)

// BuildUse is what one build took of the model that wrote it, over every question it was asked.
type BuildUse struct {
	Model            string `json:"model"`
	PromptTokens     int    `json:"prompt_tokens"`
	CompletionTokens int    `json:"completion_tokens"`
	// Estimated says that at least one question came back without the provider's count, so that its part is worked out from the length of the texts.
	Estimated bool `json:"estimated,omitempty"`
}
