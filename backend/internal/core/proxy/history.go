package proxy

import (
	"fmt"
	"strings"
)

// NormalizeHistory ensures the conversation history is compatible with strict LLM providers.
// It handles role mapping, merges consecutive messages of the same role, and
// applies optimizations to prevent context bloat and "prefill" errors.
func NormalizeHistory(history []Message, useNativeTools bool) []Message {
	if len(history) == 0 {
		return nil
	}
	prepared := make([]Message, len(history))
	for i, msg := range history {
		prepared[i] = prepareMessage(msg, useNativeTools)
	}
	merged := mergeAssistantRuns(prepared)
	fillEmptyContent(merged)
	return SanitizeHistory(merged)
}

// prepareMessage is pass 1: map roles and strip native-tool fields. When native tools are disabled, tool-role messages
// become user messages because many llama.cpp chat templates (Jinja) enforce a strict assistant-with-tool_call →
// tool-result pattern and reject orphan tool roles. The tool_call_id is embedded in the content so the model can still
// associate results with specific calls.
func prepareMessage(msg Message, useNativeTools bool) Message {
	if useNativeTools {
		return msg
	}
	out := msg
	if len(out.ToolCalls) > 0 && out.Content == "" {
		out.Content = toolCallsAsText(out.ToolCalls)
	}
	out.ToolCalls = nil
	if msg.Role == ToolRole {
		out.Role = UserRole
		if msg.ToolCallID != "" {
			out.Content = fmt.Sprintf("Tool result [%s]: %s", msg.ToolCallID, msg.Content)
		} else {
			out.Content = fmt.Sprintf("Observation: %s", msg.Content)
		}
	}
	return out
}

// toolCallsAsText writes calls in the <tool_call> form a model without native tools can read.
func toolCallsAsText(calls []ToolCall) string {
	var buf strings.Builder
	for j, tc := range calls {
		if j > 0 {
			buf.WriteString("\n")
		}
		args := tc.Function.Arguments
		if args == "" {
			args = "{}"
		}
		buf.WriteString("<tool_call>\n")
		buf.WriteString("{\"tool\": \"")
		buf.WriteString(tc.Function.Name)
		buf.WriteString("\", \"args\": ")
		buf.WriteString(args)
		buf.WriteString("}\n")
		buf.WriteString("</tool_call>")
	}
	return buf.String()
}

// mergeAssistantRuns is pass 2: merge consecutive messages of the same role to ensure alternation. Tool results
// (identified by non-empty ToolCallID) are never merged — merging a tool result with an adjacent nag message corrupts
// both and confuses the model into retrying already-successful tool calls. Only ASSISTANT messages are merged — user
// messages (including converted tool results) stay individual so the model sees clean turn boundaries and can
// distinguish a new question from old execution artifacts.
func mergeAssistantRuns(prepared []Message) []Message {
	merged := make([]Message, 0, len(prepared))
	merged = append(merged, prepared[0])
	for _, current := range prepared[1:] {
		last := &merged[len(merged)-1]
		if last.Role == current.Role && last.Role == AssistantRole && last.ToolCallID == "" && current.ToolCallID == "" {
			if current.Content != "" {
				if last.Content != "" {
					last.Content += "\n\n"
				}
				last.Content += current.Content
			}
			last.ToolCalls = append(last.ToolCalls, current.ToolCalls...)
		} else {
			merged = append(merged, current)
		}
	}
	return merged
}

// fillEmptyContent is pass 3: fill empty content with safe placeholders. Assistant messages with no content are left
// EMPTY rather than filled with "Thinking..." — the UI renders a neutral "Agent working…" state from the absence of
// content, and a fabricated placeholder would otherwise surface as reasoning-panel spam. Reasoning is captured via the
// dedicated reasoning_content / reasoning fields, not here.
func fillEmptyContent(msgs []Message) {
	for i := range msgs {
		if strings.TrimSpace(msgs[i].Content) != "" {
			continue
		}
		switch msgs[i].Role {
		case AssistantRole:
			msgs[i].Content = ""
		case UserRole, ToolRole:
			msgs[i].Content = "Tool result: (action completed, no output)"
		}
	}
}

// RepairToolPairing drops the tool calls and tool results that have no partner: a call whose result never
// followed it, and a result whose call is not earlier in the history. A chat template that checks the pairing
// (llama.cpp's Jinja templates, OpenAI) rejects such a request, and a model reads an orphaned call as a step
// still in flight. An assistant message left with neither text nor calls goes too. Calls and results without an
// id (legacy histories) are left alone. The input is not modified, and is returned as is when nothing is broken.
func RepairToolPairing(history []Message) []Message {
	answered := answeredCallIDs(history)
	kept := map[string]bool{}
	out := make([]Message, 0, len(history))
	changed := false
	for _, m := range history {
		fixed, keep, edited := repairMessage(m, answered, kept)
		changed = changed || edited
		if keep {
			out = append(out, fixed)
		}
	}
	if !changed {
		return history
	}
	return out
}

// answeredCallIDs is the ids of the calls whose result comes after them.
func answeredCallIDs(history []Message) map[string]bool {
	called, answered := map[string]bool{}, map[string]bool{}
	for _, m := range history {
		for _, c := range m.ToolCalls {
			if c.ID != "" {
				called[c.ID] = true
			}
		}
		if m.Role == ToolRole && called[m.ToolCallID] {
			answered[m.ToolCallID] = true
		}
	}
	return answered
}

// repairMessage returns a message with only its answered calls, whether to keep it, and whether it changed. kept
// collects the ids of the calls that stay, so a result is kept only after its call.
func repairMessage(m Message, answered, kept map[string]bool) (fixed Message, keep, changed bool) {
	switch {
	case m.Role == ToolRole && m.ToolCallID != "":
		return m, kept[m.ToolCallID], !kept[m.ToolCallID]
	case len(m.ToolCalls) > 0:
		calls := answeredCalls(m.ToolCalls, answered)
		if len(calls) == 0 && strings.TrimSpace(m.Content) == "" {
			return m, false, true
		}
		for _, c := range calls {
			kept[c.ID] = true
		}
		changed = len(calls) != len(m.ToolCalls)
		m.ToolCalls = calls
		return m, true, changed
	}
	return m, true, false
}

// answeredCalls returns the calls that are anonymous or have a result, without touching the input slice.
func answeredCalls(calls []ToolCall, answered map[string]bool) []ToolCall {
	out := make([]ToolCall, 0, len(calls))
	for _, c := range calls {
		if c.ID == "" || answered[c.ID] {
			out = append(out, c)
		}
	}
	return out
}

// SanitizeHistory strips non-essential fields to minimize context overhead.
// : Strict Token-Only Normalization.
func SanitizeHistory(history []Message) []Message {
	sanitized := make([]Message, len(history))
	for i, msg := range history {
		sanitized[i] = Message{
			Role:       msg.Role,
			Content:    msg.Content,
			ToolCalls:  msg.ToolCalls,
			ToolCallID: msg.ToolCallID,
		}
	}
	return sanitized
}
