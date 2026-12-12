// tool_exec_salvage.go — recovering a write whose arguments were cut off mid-JSON, and the JSON-field helpers it uses.
// Moved out of tool_exec.go unchanged (same package).
package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"llm-proxy/internal/core/assistant/usage"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/models"
)

const salvageMinContentLen = 100 // min chars of recovered content to treat as final report

// salvageTruncatedWrite recovers write/append content from invalid (often truncated)
// tool args, optionally best-effort persists to the intended path when recoverable,
// and always returns the report for natural completion. Persist failure never aborts.
// handled=false means this call is not a salvageable write/append.
func (a *Agent) salvageTruncatedWrite(
	ctx context.Context,
	tc proxy.ToolCall,
	history *[]proxy.Message,
	mu *sync.Mutex,
) (report string, handled bool) {
	report = trySalvageWriteContent(tc)
	if report == "" {
		return "", false
	}

	path := strings.TrimSpace(extractToolArgField(tc.Function.Arguments, "path"))
	resultMeta := map[string]string{
		"warning":  "arguments truncated; report recovered from partial content",
		"chars":    fmt.Sprintf("%d", len(report)),
		"salvaged": "true",
	}

	a.deps.Logger.Info("salvaged truncated write content as final report",
		"name", tc.Function.Name, "chars", len(report), "path", path)

	if path == "" {
		a.deps.Logger.Warn("salvaged without path; workspace file not updated",
			"name", tc.Function.Name)
		resultMeta["persisted"] = "false"
		resultMeta["reason"] = "path not recoverable from truncated args"
	} else {
		resultMeta["path"] = path
		if err := a.persistSalvagedWrite(ctx, tc, path, report); err != nil {
			a.deps.Logger.Warn("salvaged write persist failed; completing with recovered report",
				"name", tc.Function.Name, "path", path, "error", err)
			resultMeta["persisted"] = "false"
			resultMeta["persist_error"] = err.Error()
		} else {
			a.deps.Logger.Info("salvaged write persisted to workspace",
				"name", tc.Function.Name, "path", path, "chars", len(report))
			resultMeta["persisted"] = "true"
		}
	}

	mu.Lock()
	a.appendToolResult(history, tc, resultMeta)
	mu.Unlock()
	a.notifyToolCall(tc)
	a.notifyToolResult(tc.ID, tc.Function.Name, resultMeta)
	return report, true
}

// persistSalvagedWrite rebuilds valid write/append args and executes via Engine.
// Guardrail denial or FS errors are returned to the caller; completion still proceeds.
func (a *Agent) persistSalvagedWrite(ctx context.Context, tc proxy.ToolCall, path, content string) error {
	argsJSON, err := json.Marshal(map[string]string{
		"path":    path,
		"content": content,
	})
	if err != nil {
		return fmt.Errorf("marshal salvaged args: %w", err)
	}
	fixed := proxy.ToolCall{
		ID:   tc.ID,
		Type: tc.Type,
		Function: proxy.FunctionCall{
			Name:      tc.Function.Name,
			Arguments: string(argsJSON),
		},
	}
	if fixed.Type == "" {
		fixed.Type = "function"
	}

	if a.deps.Guardrails != nil {
		if grErr := a.deps.Guardrails.ValidateToolCall(ctx, fixed, a.config.WorkspaceID); grErr != nil {
			return fmt.Errorf("guardrail: %w", grErr)
		}
	}
	if a.deps.Engine == nil {
		return fmt.Errorf("engine not configured")
	}

	toolCtx := models.WithWorkspaceID(ctx, a.config.WorkspaceID)
	_, execErr := a.deps.Engine.ExecuteTool(toolCtx, fixed)
	if execErr != nil {
		return execErr
	}
	if t := usage.FromContext(ctx); t != nil {
		t.AddToolCall(tc.Function.Name)
	}
	return nil
}

// trySalvageWriteContent recovers a truncated write_file/append_file content
// field so long Markdown reports still complete when native tool-arg JSON is cut.
func trySalvageWriteContent(tc proxy.ToolCall) string {
	switch tc.Function.Name {
	case models.ToolFileWrite, models.ToolFileAppend:
	default:
		return ""
	}
	content := extractToolArgField(tc.Function.Arguments, "content")
	if len(strings.TrimSpace(content)) < salvageMinContentLen {
		return ""
	}
	return content
}

// extractToolArgField returns a string field from tool-call args JSON.
// Uses normal unmarshal first, then truncated-JSON walk for incomplete args.
func extractToolArgField(raw, field string) string {
	var args map[string]any
	if err := json.Unmarshal([]byte(raw), &args); err == nil {
		if val, ok := args[field].(string); ok {
			return val
		}
		return ""
	}
	return extractTruncatedJSONField(raw, field)
}

// extractTruncatedJSONField extracts a string field from JSON that may be cut
// mid-value (missing closing quote/brace). Decodes escapes via strconv.Unquote.
func extractTruncatedJSONField(raw, field string) string {
	start := indexJSONStringValueStart(raw, field)
	if start < 0 || start >= len(raw) {
		return ""
	}
	body := scanJSONStringBody(raw[start:])
	if body == "" {
		return ""
	}
	decoded, err := strconv.Unquote(`"` + body + `"`)
	if err == nil {
		return decoded
	}
	// Truncation mid-escape (e.g. trailing \): drop incomplete tail and retry.
	if trimmed := trimIncompleteJSONEscape(body); trimmed != body {
		if decoded, err = strconv.Unquote(`"` + trimmed + `"`); err == nil {
			return decoded
		}
		body = trimmed
	}
	// Last resort: return body with common complete escapes applied.
	return fallbackDecodeJSONString(body)
}

// indexJSONStringValueStart finds the byte offset of a JSON string value for field.
// Accepts "field":", "field": ", and "field" : " forms used by models/servers.
func indexJSONStringValueStart(raw, field string) int {
	prefixes := []string{
		`"` + field + `":"`,
		`"` + field + `": "`,
		`"` + field + `" : "`,
	}
	for _, p := range prefixes {
		if i := strings.Index(raw, p); i != -1 {
			return i + len(p)
		}
	}
	return -1
}

// scanJSONStringBody returns the raw JSON string contents (still escaped) up to
// an unescaped closing quote, or the remainder if the value was truncated.
func scanJSONStringBody(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' {
			i++ // skip escaped byte; may be past end if truncated
			continue
		}
		if s[i] == '"' {
			return s[:i]
		}
	}
	return s
}

func trimIncompleteJSONEscape(s string) string {
	if strings.HasSuffix(s, `\`) && !strings.HasSuffix(s, `\\`) {
		return strings.TrimSuffix(s, `\`)
	}
	// Incomplete \uXXXX
	if i := strings.LastIndex(s, `\u`); i >= 0 && len(s)-i < 6 {
		// Ensure the \u is not itself escaped (odd number of backslashes before u is rare; simple check)
		if i == 0 || s[i-1] != '\\' {
			return s[:i]
		}
	}
	return s
}

func fallbackDecodeJSONString(s string) string {
	replacer := strings.NewReplacer(
		`\n`, "\n",
		`\t`, "\t",
		`\r`, "\r",
		`\"`, `"`,
		`\\`, `\`,
	)
	return replacer.Replace(s)
}
