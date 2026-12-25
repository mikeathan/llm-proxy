package logging

import (
	"slices"
	"strings"
)

// secretFlags are llama-server's flags whose value is a credential.
var secretFlags = []string{"--api-key", "--hf-token", "-hft"}

const hiddenValue = "[hidden]"

// MaskArgs returns a program's arguments for a log line, with the value of every credential flag hidden. args is not changed.
func MaskArgs(args []string) []string {
	out := slices.Clone(args)
	for i := 0; i < len(out); i++ {
		flag, _, joined := strings.Cut(out[i], "=")
		if !slices.Contains(secretFlags, flag) {
			continue
		}
		if joined {
			out[i] = flag + "=" + hiddenValue
		} else if i+1 < len(out) {
			i++
			out[i] = hiddenValue
		}
	}
	return out
}
