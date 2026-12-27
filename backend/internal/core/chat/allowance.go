package chat

import (
	"errors"

	"llm-proxy/models"
)

// How much a one-shot call may ask the model to write, sized from the model's own window and not a fixed number: a small local window leaves little
// room after a long prompt, and a capable model must not be held to that.
const (
	// AllowanceFloor is the least a call may be given and still be worth making; below it the call is refused, with ErrTooLong, not sent to fail.
	AllowanceFloor = 1024
	// allowanceCeiling is the most asked for when the model publishes no output cap of its own: the same as a chat turn.
	allowanceCeiling = 8192
	// allowanceMargin covers the chat template and the tokens the estimate misses.
	allowanceMargin = 256
	bytesPerToken   = models.BytesPerToken
	// codeBytesPerToken is for markup and script; see TokensToRepeat.
	codeBytesPerToken = models.CodeBytesPerToken
)

// ErrTooLong is a question that leaves the model's window too little room to answer.
var ErrTooLong = errors.New("the question is too long for this model's window")

// TokensToRepeat is the least allowance that lets a model write back bytes of code it was shown, with some change. Code is denser than prose (3.1 bytes a
// token measured on a widget), so it counts for more here than in the estimate of the prompt, and the part that estimate missed is added too.
func TokensToRepeat(bytes int) int {
	if bytes <= 0 {
		return 0
	}
	return bytes/codeBytesPerToken + (bytes/codeBytesPerToken - bytes/bytesPerToken) + allowanceMargin
}

// OneShotAllowance returns the max_tokens for a one-shot call. window is the model's context window in tokens (0 when unknown: nothing is
// clamped), outputCap the most the model can write in one answer (0 when unknown), and promptBytes the size of the system and user text. The ceiling is
// the model's own output cap, never less than a chat turn's, so a capable model is not restricted; the room is what the window leaves after the prompt.
// It fails with ErrTooLong when that room is under AllowanceFloor.
func OneShotAllowance(window, outputCap, promptBytes int) (int, error) {
	ceiling := max(outputCap, allowanceCeiling)
	if window <= 0 {
		return ceiling, nil
	}
	room := window - promptBytes/bytesPerToken - allowanceMargin
	if room < AllowanceFloor {
		return 0, ErrTooLong
	}
	return min(ceiling, room), nil
}
