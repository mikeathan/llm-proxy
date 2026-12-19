// session_contenttools.go — tool calls written as text, the bare-action-marker check, premature-termination detection
// and the memory flush before a turn. Moved out of session.go unchanged (same package).
package assistant

import (
	"strings"

	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/models"
)

// endsWithBareActionMarker reports whether the last non-empty line of content
// is exactly the ReAct Action delimiter ("Action:"). The system prompt's own
// Thought -> Action contract places a bare "Action:" line immediately before
// every tool call; content that ends there means the generation stopped (EOS)
// before the tool call was emitted — an incomplete turn, never a final report.
// Matching the full line — not a word suffix — keeps a legitimate final
// report that merely mentions "...the action:" from being rejected.
func endsWithBareActionMarker(content string) bool {
	lines := strings.Split(content, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		return strings.EqualFold(line, "action:")
	}
	return false
}

// hasToolCallMarker checks whether content contains XML-like markers that
// indicate the model was attempting a tool call, even when neither parser
// found a complete, parseable call (e.g., stream truncation before the
// closing tag left an incomplete <tool_call or <function block).
// Markers are matched case-insensitively, mirroring the regex parsers'
// (?is) flags.
func hasToolCallMarker(content string) bool {
	lower := strings.ToLower(content)
	markers := []string{
		"<tool_call", "</tool_call", "<|tool_call", "[tool_calls]",
		"<function", "</function",
		"<tool ", "<tool>",
	}
	for _, m := range markers {
		if strings.Contains(lower, m) {
			return true
		}
	}
	return false
}

// handleContentToolCalls tries XML parsing first (broader coverage), then
// native format if the model is in native-tools mode.  Returns the first
// ParseError if both fail — the caller feeds it back as guidance.
func (a *Agent) handleContentToolCalls(msg *proxy.Message) *proxy.ParseError {
	if msg.Content == "" {
		return nil
	}
	cleaned, calls, parseErr := proxy.ParseContentToolCalls(msg.Content)
	msg.Content = cleaned
	if parseErr == nil && len(calls) > 0 {
		msg.ToolCalls = append(msg.ToolCalls, calls...)
		a.deps.Logger.Debug("xml tool calls parsed from content", "count", len(calls))
		return nil
	}

	// Native-format fallback. Previously gated on UseNativeTools, but a model
	// that natively emits <function=name><parameter>… text does so REGARDLESS of
	// mode — e.g. when the capability probe failed (server loading/restarting)
	// and the run fell back to XML text mode, a native-format model kept
	// writing <function=…> blocks and every turn died with a parse error
	// (2026-08-31 smoke-test run). Try the native parser as a fallback in
	// every mode; it only matches the specific native tags, so it cannot
	// misfire on conversational text.
	{
		nativeCleaned, nativeCalls, nativeErr := proxy.ParseNativeToolCalls(msg.Content)
		if nativeErr == nil && len(nativeCalls) > 0 {
			msg.Content = nativeCleaned
			msg.ToolCalls = append(msg.ToolCalls, nativeCalls...)
			a.deps.Logger.Debug("native format tool calls parsed from content", "count", len(nativeCalls))
			return nil
		}
		// Prefer the native parser's error when it found tags (XMLFound=true)
		// but the XML parser didn't — it means the model used native format
		// tags (<function name=...>) rather than XML format (<tool_call>).
		if nativeErr != nil && nativeErr.XMLFound && !parseErr.XMLFound {
			return nativeErr
		}
	}

	// Both parsers failed and reported XMLFound=false, but the content has
	// visible tool-call markers (e.g. truncated <tool_call or <function).
	// The model was attempting a call — don't let the preceding text be
	// treated as a natural completion.
	if parseErr != nil && !parseErr.XMLFound && hasToolCallMarker(msg.Content) {
		return &proxy.ParseError{XMLFound: true, JSONError: proxy.ErrMsgIncompleteToolCall}
	}

	return parseErr
}

func (a *Agent) precededByToolResult(history []proxy.Message) bool {
	if len(history) < 2 {
		return false
	}
	last := history[len(history)-1]
	if last.Role != proxy.AssistantRole ||
		len(last.ToolCalls) > 0 ||
		strings.TrimSpace(last.Content) == "" {
		return false
	}
	prev := previousConversationMessage(history[:len(history)-1])
	return prev != nil && prev.Role == proxy.ToolRole
}

func (a *Agent) countConsecutiveChat(history []proxy.Message) int {
	chatCount := 0
	var lastContent string
	for j := len(history) - 1; j >= 0; j-- {
		if history[j].Role == proxy.AssistantRole && len(history[j].ToolCalls) == 0 {
			current := strings.TrimSpace(history[j].Content)
			if lastContent != "" && len(current) > sessionMinMonologueLen && strings.Contains(lastContent, current[:len(current)/2]) {
				chatCount += 2
			} else {
				chatCount++
			}
			lastContent = current
		} else {
			break
		}
	}
	return chatCount
}

func (a *Agent) isPrematureTermination(msg proxy.Message, history []proxy.Message) bool {
	content := strings.TrimSpace(msg.Content)
	if content == "" {
		// Reasoning-only is NOT premature — the model is thinking and should be
		// nagged to produce an action, not terminated.
		if len(msg.ReasoningContent) > 0 {
			return false
		}
		return len(msg.ToolCalls) == 0
	}
	if len(history) >= 2 {
		last := history[len(history)-1]
		if last.Role == proxy.AssistantRole && strings.TrimSpace(last.Content) == content {
			prev := history[len(history)-2]
			if prev.Role == proxy.AssistantRole && strings.TrimSpace(prev.Content) == content {
				return true
			}
		}
	}
	return false
}

// historySavedMemory reports whether the run has already called memory_update.
func historySavedMemory(history []proxy.Message) bool {
	for _, m := range history {
		for _, tc := range m.ToolCalls {
			if tc.Function.Name == models.ToolMemoryUpdate {
				return true
			}
		}
	}
	return false
}

func (s *runSession) maybeFlushMemoryBeforeTurn() {
	if s.agent.deps.MemoryStore == nil || s.prompt.memoryFlushSent || !s.agent.config.EnableHotMemory {
		return
	}
	// The flush asks the model to call memory_update: a profile that does not offer it has nothing to ask.
	if !s.agent.config.Profile.MemorySave.OffersWriteTools() {
		return
	}
	// The operator's own chat already carries narrower save guidance (what to
	// save, and to save before answering), and a playbook may govern saving; a
	// generic "save anything important" would contradict both. Nor is it needed
	// once the run has saved.
	if s.agent.guidesMemorySaves() || historySavedMemory(s.history) {
		return
	}

	totalChars := HistoryChars(s.history)
	if totalChars == 0 || s.agent.config.ContextBudget == 0 {
		return
	}

	ratio := float64(totalChars) / float64(s.agent.config.ContextBudget)
	if ratio < MemoryFlushRatio {
		return
	}

	s.history = append(s.history, proxy.Message{
		Role:    proxy.UserRole,
		Content: prompts.PreSieveMemoryNudge,
	})
	s.prompt.memoryFlushSent = true
}
