package mcpclient

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
)

// MaxReadBytes is the most a script's input from a saved MCP read may be; the same cap as an HTTP read's body. A bigger answer is refused, never cut:
// a cut JSON fails to parse or parses wrong.
const MaxReadBytes = 1 << 20

// RawJSON is the answer of a saved read as JSON a script can work on, or the reason there is none. It is not Result: that joins text blocks, cuts at a
// cap and strips characters, which suits the words a model reads and spoils a document a program parses (ADR-0154). An error result fails; else the
// structured content; else exactly one text block that parses as a JSON object or list. The reason is a fixed phrase.
func RawJSON(r *mcp.CallToolResult) (json.RawMessage, string) {
	if r == nil {
		return nil, "the tool answered nothing"
	}
	if r.IsError {
		return nil, errorReason(r)
	}
	raw, why := rawBytes(r)
	if why != "" {
		return nil, why
	}
	if len(raw) > MaxReadBytes {
		return nil, "the tool's answer is too large for a script"
	}
	raw = bytes.TrimSpace(raw)
	var probe any
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil, "the tool's answer is not JSON"
	}
	switch probe.(type) {
	case map[string]any, []any:
	default:
		return nil, "the tool's answer is not a JSON object or list"
	}
	var out bytes.Buffer
	if err := json.Compact(&out, raw); err != nil {
		return nil, "the tool's answer is not JSON"
	}
	return out.Bytes(), ""
}

// rawBytes is the one place a result holds its JSON: the structured content, else the only text block.
func rawBytes(r *mcp.CallToolResult) ([]byte, string) {
	if r.StructuredContent != nil {
		b, err := json.Marshal(r.StructuredContent)
		if err != nil {
			return nil, "the tool's structured answer could not be written as JSON"
		}
		return b, ""
	}
	if len(r.Content) != 1 {
		return nil, fmt.Sprintf("the tool answered with %d parts; a script needs one JSON answer", len(r.Content))
	}
	text, ok := asText(r.Content[0])
	if !ok {
		return nil, "the tool did not answer with text a script can read as JSON"
	}
	return []byte(text), ""
}

func asText(c mcp.Content) (string, bool) {
	switch v := c.(type) {
	case mcp.TextContent:
		return v.Text, true
	case *mcp.TextContent:
		return v.Text, true
	}
	return "", false
}

// maxErrorReason bounds the server's own words in a refusal: enough for "device not found", not a page.
const maxErrorReason = 400

// errorReason is the fixed phrase plus what the server said, cleaned and cut. The owner who saved the read sees it, so a wrong argument shows its cause.
func errorReason(r *mcp.CallToolResult) string {
	const base = "the tool reported an error"
	var parts []string
	for _, c := range r.Content {
		if t, ok := asText(c); ok && strings.TrimSpace(t) != "" {
			parts = append(parts, t)
		}
	}
	said := Text(strings.Join(parts, " "), maxErrorReason)
	if said == "" {
		return base
	}
	return base + ": " + said
}
