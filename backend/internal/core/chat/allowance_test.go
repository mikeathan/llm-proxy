package chat

import (
	"errors"
	"testing"
)

// The allowance follows the model: a cloud model gets its own cap, a small local window gets what is left after the prompt, and a prompt that leaves
// no room is refused before the call.
func TestOneShotAllowance(t *testing.T) {
	const watch = 21000 // a 30-item watch: about 5,000 tokens
	for _, c := range []struct {
		name                   string
		window, outCap, prompt int
		want                   int
		err                    error
	}{
		{"cloud at its published cap", 128_000, 16_384, watch, 16_384, nil},
		{"cloud with no known cap gets a chat turn's", 128_000, 0, watch, 8192, nil},
		{"cloud with an unknown window is not clamped", 0, 0, watch, 8192, nil},
		{"local 16k", 16_384, 0, watch, 8192, nil},
		{"local 8k leaves what the prompt did not use", 8192, 0, watch, 8192 - watch/4 - 256, nil},
		{"local 8k with a prompt that fills it is refused", 8192, 0, 32_000, 0, ErrTooLong},
	} {
		got, err := OneShotAllowance(c.window, c.outCap, c.prompt)
		if !errors.Is(err, c.err) || got != c.want {
			t.Errorf("%s: got %d, %v; want %d, %v", c.name, got, err, c.want, c.err)
		}
	}
}

// A change is answered with the whole code again, so the room it needs is counted before minutes of writing are spent on an answer that is cut off.
func TestTokensToRepeat(t *testing.T) {
	const window = 16_384
	for bytes, fits := range map[int]bool{0: true, 9_500: true, 20_000: true, 30_000: false, 48_000: false} {
		room, err := OneShotAllowance(window, 12_000, bytes+4_000)
		if got := err == nil && room >= TokensToRepeat(bytes); got != fits {
			t.Errorf("%d bytes on a 16k window: fits = %v (room %d, needs %d), want %v", bytes, got, room, TokensToRepeat(bytes), fits)
		}
	}
}
