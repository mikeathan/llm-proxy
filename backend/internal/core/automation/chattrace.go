package automation

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"llm-proxy/internal/core/tools"
	"llm-proxy/models"
)

const (
	// traceArgLimit and traceFinalLimit bound what a trace carries into the drafting prompt: the draft needs the shape of
	// the work, not whole pages.
	traceArgLimit   = 400
	traceFinalLimit = 1200
	// defaultDraftName is the automation name when the chat has no title to slug.
	defaultDraftName = "chat-automation"
	// SuggestDaily and SuggestManual are the trigger kinds SuggestTrigger returns; the UI turns them into a Schedule.
	SuggestDaily  = "daily"
	SuggestManual = "manual"
)

var (
	nonSlug   = regexp.MustCompile(`[^a-z0-9]+`)
	dailyHint = regexp.MustCompile(`(?i)\b(every (morning|day|evening|night)|daily|each (morning|day))\b`)
)

// TraceCall is one successful tool call of a chat, arguments redacted and cut.
type TraceCall struct {
	Tool string `json:"tool"`
	Args string `json:"args"`
}

// ChatTrace is what a finished chat did, read without a model: the user's goals, the calls that worked in order, the
// tools that failed at least once, and the last answer. It is the shared input of the automation draft and (later) a goal draft.
type ChatTrace struct {
	Goals       []string    `json:"goals"`
	Calls       []TraceCall `json:"calls"`
	UsedTools   []string    `json:"used_tools"`
	FailedTools []string    `json:"failed_tools"`
	FinalAnswer string      `json:"final_answer"`
}

// ExtractChatTrace walks a chat history. A tool result that starts with "error" (any case) marks its call failed; the
// failed call is not a step, but its tool is listed so the draft can warn. Pure: no model, no I/O.
func ExtractChatTrace(history []models.Message) ChatTrace {
	var tr ChatTrace
	pending := map[string]models.ToolCall{}
	for _, m := range history {
		switch m.Role {
		case models.UserRole:
			if strings.TrimSpace(m.Content) != "" {
				tr.Goals = append(tr.Goals, tools.RedactSecrets(strings.TrimSpace(m.Content)))
			}
		case models.AssistantRole:
			for _, tc := range m.ToolCalls {
				pending[tc.ID] = tc
			}
			if len(m.ToolCalls) == 0 && strings.TrimSpace(m.Content) != "" && m.Error == "" {
				tr.FinalAnswer = truncate(tools.RedactSecrets(strings.TrimSpace(m.Content)), traceFinalLimit)
			}
		case models.ToolRole:
			tr.addResult(pending[m.ToolCallID], m.Content)
		}
	}
	return tr
}

func (tr *ChatTrace) addResult(tc models.ToolCall, content string) {
	name := tc.Function.Name
	if name == "" {
		return
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(content)), "error") {
		if !slices.Contains(tr.FailedTools, name) {
			tr.FailedTools = append(tr.FailedTools, name)
		}
		return
	}
	tr.Calls = append(tr.Calls, TraceCall{Tool: name, Args: truncate(tools.RedactSecrets(tc.Function.Arguments), traceArgLimit)})
	if !slices.Contains(tr.UsedTools, name) {
		tr.UsedTools = append(tr.UsedTools, name)
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// Defaults are the least-privilege settings a draft starts from.
type Defaults struct {
	Name         string
	AllowedTools []string
	NetworkGrant models.NetworkScope
}

// DraftDefaults derives the automation's name, tool list and network grant from the trace. The grant is "none" only when
// nothing the chat did could reach a network (no governed network tool and no terminal command); otherwise it is left to
// inherit: a draft never widens, and it does not guess a host list.
func DraftDefaults(tr ChatTrace, title string, existing []string) Defaults {
	grant := models.NetworkScopeNone
	for _, name := range tr.UsedTools {
		if spec, ok := models.SpecOf(name); !ok || spec.Reach != models.ReachNone || name == models.ToolTerminalExecute {
			grant = models.NetworkScopeInherit
		}
	}
	return Defaults{Name: uniqueName(slug(title), existing), AllowedTools: slices.Clone(tr.UsedTools), NetworkGrant: grant}
}

func slug(title string) string {
	s := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(title), "-"), "-")
	if s == "" {
		return defaultDraftName
	}
	return s
}

func uniqueName(base string, existing []string) string {
	name := base
	for n := 2; slices.Contains(existing, name); n++ {
		name = base + "-" + strconv.Itoa(n)
	}
	return name
}

// SuggestTrigger reads the user's own words: a daily hint gives "daily", anything else "manual". The user confirms it.
func SuggestTrigger(goals []string) string {
	for _, g := range goals {
		if dailyHint.MatchString(g) {
			return SuggestDaily
		}
	}
	return SuggestManual
}
