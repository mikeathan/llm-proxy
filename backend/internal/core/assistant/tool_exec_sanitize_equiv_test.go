package assistant

import (
	"encoding/json"
	"errors"
	"math/rand"
	"strings"
	"testing"

	"llm-proxy/internal/core/assistant/failures"
)

// sanitizeToolArgsReference is the implementation before it was split into quoteScan; kept here only to prove the refactor changed nothing. Delete it, with its differential test, when sanitizeToolArgs changes on purpose.
func sanitizeToolArgsReference(raw string, originalErr error) string {
	if raw == "" {
		return ""
	}
	if failures.IsTruncationError(originalErr.Error()) {
		return ""
	}

	// Walk the JSON tracking string boundaries with a simple state machine.
	// When we encounter a '"' that lies inside a value string rather than
	// at a structural position (object key, array element), escape it.
	var result strings.Builder
	result.Grow(len(raw) + 64)
	inKey := false      // currently inside an object key
	inStr := false      // currently inside a string (key or value)
	afterColon := false // the last structural token was ':'

	for i := 0; i < len(raw); i++ {
		b := raw[i]

		if b == '\\' {
			result.WriteByte(b)
			if i+1 < len(raw) {
				i++
				result.WriteByte(raw[i])
			}
			continue
		}

		if b == '"' {
			if !inStr {
				// Opening quote — determine if this is a key or value
				inStr = true
				inKey = !afterColon
				afterColon = false
				result.WriteByte(b)
				continue
			}
			// Closing quote or embedded quote inside value
			inStr = false
			if inKey {
				inKey = false
				result.WriteByte(b)
				continue
			}
			// We were in a value string.  Peek ahead to see if this quote
			// is structural (closing the value) or embedded (needs escaping).
			peekEnd := i + 1
			for peekEnd < len(raw) && raw[peekEnd] == ' ' {
				peekEnd++
			}
			if peekEnd >= len(raw) || raw[peekEnd] == ',' || raw[peekEnd] == '}' || raw[peekEnd] == ']' {
				// Structural closing quote — keep as-is
				afterColon = false
				result.WriteByte(b)
				continue
			}
			// Embedded quote — escape it
			result.WriteByte('\\')
			result.WriteByte(b)
			inStr = true // still inside the string
			continue
		}

		if b == ':' && !inStr {
			afterColon = true
			result.WriteByte(b)
			continue
		}

		if (b == ',' || b == '{' || b == '[') && !inStr {
			afterColon = false
			result.WriteByte(b)
			continue
		}

		result.WriteByte(b)
	}

	sanitized := result.String()
	if sanitized == raw {
		return ""
	}
	if err := json.Unmarshal([]byte(sanitized), &map[string]any{}); err != nil {
		return ""
	}
	return sanitized
}

// The split scanner must agree with the original on every input: fixed cases that matter and many random strings built from the characters the
// scanner reacts to.
func TestSanitizeToolArgsMatchesTheOriginalImplementation(t *testing.T) {
	err := errors.New("invalid character 'x' after object key:value pair")
	fixed := []string{
		``, `{}`, `{"a":"b"}`, `{"a":"say "hi" now"}`, `{"a":"x","b":"y "z" w"}`, `{"cmd":"echo "a" && echo "b""}`,
		`{"a":"back\\slash \" quoted "x" end"}`, `{"a": "spaced "q" ", "b": 1}`, `{"a":["x "y" z","w"]}`, `{"a":"unterminated "x`, `"just a string"`, `{"a":"b"`,
	}
	for _, raw := range fixed {
		if got, want := sanitizeToolArgs(raw, err), sanitizeToolArgsReference(raw, err); got != want {
			t.Errorf("%q: got %q, want %q", raw, got, want)
		}
	}
	alphabet := []string{`"`, `"`, `\\`, `:`, `,`, `{`, `}`, `[`, `]`, ` `, `a`, `b`, `1`}
	r := rand.New(rand.NewSource(1))
	for n := 0; n < 20000; n++ {
		var b strings.Builder
		for i, l := 0, r.Intn(24); i < l; i++ {
			b.WriteString(alphabet[r.Intn(len(alphabet))])
		}
		raw := b.String()
		if got, want := sanitizeToolArgs(raw, err), sanitizeToolArgsReference(raw, err); got != want {
			t.Fatalf("%q: got %q, want %q", raw, got, want)
		}
	}
	// A truncation error is refused by both before any scanning.
	trunc := errors.New("unexpected end of JSON input")
	if sanitizeToolArgs(`{"a":"x "y" z"}`, trunc) != "" || sanitizeToolArgsReference(`{"a":"x "y" z"}`, trunc) != "" {
		t.Error("a truncation error must give no fix")
	}
}
