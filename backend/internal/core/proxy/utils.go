package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	stacksdk "llm-proxy-stacks/sdk"
	"llm-proxy/models"
)

// MaxReturnChars is the default cap on returned tool-output characters.
const MaxReturnChars = 3000

// DefaultTruncateMarker is the verbose marker used for tool-result truncation.
// It is a format string with one verb: %d = truncated character count. The
// head is prepended and the tail is appended automatically.
const DefaultTruncateMarker = "\n\n... [SYSTEM TRUNCATED %d CHARACTERS] ...\n\nSYSTEM NOTE: Output too large. Use targeted tools to access specific segments.\n"

// TruncateResult performs head-and-tail truncation, keeping the first and last
// `limit/2` characters. marker is formatted with the truncated character count
// (%d); an empty marker defaults to DefaultTruncateMarker. The tail is always
// appended after the marker so callers need not embed it.
func TruncateResult(content string, limit int, marker string) string {
	if limit <= 0 {
		limit = MaxReturnChars
	}
	if len(content) <= limit {
		return content
	}
	half := limit / 2
	head := content[:half]
	tail := content[len(content)-half:]
	truncatedCount := len(content) - limit
	if marker == "" {
		marker = DefaultTruncateMarker
	}
	if strings.Contains(marker, "%d") {
		marker = fmt.Sprintf(marker, truncatedCount)
	}
	return head + marker + tail
}

// ResultCap is how many characters the agent keeps of a tool call's result: the turn's cap set on ctx (models.WithResultCap),
// never below MaxReturnChars, or MaxReturnChars when none is set. A tool that sizes its own output to it is not cut again.
func ResultCap(ctx context.Context) int {
	if n, ok := models.ResultCapFrom(ctx); ok {
		return max(n, MaxReturnChars)
	}
	return MaxReturnChars
}

// EncodedLen is the length of s as a JSON string, quotes included: the length the agent compares with the cap when it writes a
// tool result, where quotes, backslashes, newlines and "&", "<", ">" grow.
func EncodedLen(s string) int {
	encoded, err := json.Marshal(s)
	if err != nil {
		return len(s)
	}
	return len(encoded)
}

// FitCount is the largest n in [0, total] for which render(n), a result that lists the first n of total items, encodes within
// capChars; 0 when not even an empty list fits. A list tool uses it to leave out whole items instead of having its result cut
// in the middle, so every item it reports is one the model reads. render must grow with n.
func FitCount(total, capChars int, render func(n int) (string, error)) (int, error) {
	fits := func(n int) (bool, error) {
		text, err := render(n)
		return EncodedLen(text) <= capChars, err
	}
	if ok, err := fits(total); ok || err != nil {
		return total, err
	}
	lo, hi := 0, total-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		ok, err := fits(mid)
		if err != nil {
			return 0, err
		}
		if ok {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo, nil
}

// TruncateResultDefault truncates with the default 3000-char limit and verbose marker.
func TruncateResultDefault(content string) string {
	return TruncateResult(content, MaxReturnChars, DefaultTruncateMarker)
}

// TruncateLines implements line-based head-and-tail truncation.
// Phase 3: Structural Truncation for list_directory, grep, etc.
func TruncateLines(lines []string, maxLines int) string {
	if len(lines) <= maxLines {
		return strings.Join(lines, "\n")
	}

	half := maxLines / 2
	head := lines[:half]
	tail := lines[len(lines)-half:]

	return fmt.Sprintf("%s\n... [SYSTEM: %d lines omitted for space] ...\n%s",
		strings.Join(head, "\n"), len(lines)-maxLines, strings.Join(tail, "\n"))
}

// DecodeToolArgs decodes JSON tool-call arguments into target. Empty input
// returns nil and leaves target untouched (the empty-args case is a no-op
// rather than a parse error). The reader is the stacks' own (stacksdk.DecodeArgs):
// its error names each wrong field for the model, and a number or a yes or no sent
// as text is read. The guardrails and the tools both decode here, so a check never
// reads a call differently from the tool it guards.
func DecodeToolArgs(raw string, target any) error {
	return stacksdk.DecodeArgs(json.RawMessage(raw), target)
}

// RepairToolArgs returns a call's arguments as the tool's JSON schema asks, where what was sent can mean only one thing, and what it repaired (fields and
// kinds, never values). The guardrails and the tool must both be given the repaired call.
func RepairToolArgs(raw string, schema json.RawMessage) (fixed string, repairs []string) {
	out, repairs := stacksdk.RepairArgs(json.RawMessage(raw), schema)
	return string(out), repairs
}
