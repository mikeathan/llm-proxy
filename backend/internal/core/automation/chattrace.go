package automation

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/tools"
	"llm-proxy/models"
)

const (
	// traceArgLimit and traceFinalLimit bound what a trace carries into the drafting prompt: the draft needs the shape of
	// the work, not whole pages.
	traceArgLimit   = 400
	traceFinalLimit = 1200
	traceGoalLimit  = 600
	// maxTraceGoals and maxTraceCalls bound a long chat's prompt to a local model: the first goals and calls say what the job is.
	maxTraceGoals = 6
	maxTraceCalls = 40
	// maxSlug leaves room for a "-NN" suffix inside the 64 characters an automation name may have.
	maxSlug = 48
	// defaultDraftName is the automation name when the chat has no title to slug.
	defaultDraftName = "chat-automation"
	// SuggestDaily, SuggestFile and SuggestManual are the trigger kinds SuggestTrigger returns; the UI turns them into a Schedule.
	SuggestDaily  = "daily"
	SuggestFile   = "file"
	SuggestManual = "manual"
)

var (
	nonSlug   = regexp.MustCompile(`[^a-z0-9]+`)
	dailyHint = regexp.MustCompile(`(?i)\b(every (morning|day|evening|night)|daily|each (morning|day))\b`)
	// fileHint finds "when a file arrives in <folder>" and "each new file in <folder>": only a folder the user named, never one guessed.
	fileHint = regexp.MustCompile(`(?i)\b(?:new|each|every|when (?:a |an )?(?:new )?)\s*files?\s+(?:arrives?\s+|lands?\s+|appears?\s+)?(?:in|into|to)\s+(?:the\s+)?([\w][\w./-]*)`)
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
	// LastTurnFailed is true when the chat's last answer is a run failure: what it did is not a reliable model of the job.
	LastTurnFailed bool `json:"last_turn_failed"`
}

// ExtractChatTrace walks a chat history. A failed call is not a step, but its tool is listed so the draft can warn. skip drops
// messages the agent injected itself (nudges), which are not the user's words; nil skips none. Pure: no model, no I/O.
func ExtractChatTrace(history []models.Message, skip func(models.Message) bool) ChatTrace {
	var tr ChatTrace
	pending := map[string]models.ToolCall{}
	for _, m := range history {
		if skip != nil && skip(m) {
			continue
		}
		switch m.Role {
		case models.UserRole:
			tr.addGoal(m.Content)
		case models.AssistantRole:
			tr.addAssistant(m, pending)
		case models.ToolRole:
			tr.addResult(pending[m.ToolCallID], m.Content)
		}
	}
	return tr
}

func (tr *ChatTrace) addGoal(content string) {
	if text := strings.TrimSpace(content); text != "" && len(tr.Goals) < maxTraceGoals {
		tr.Goals = append(tr.Goals, truncate(tools.RedactSecrets(text), traceGoalLimit))
	}
}

// addAssistant remembers the calls an assistant message made and, for a plain answer, the last answer.
func (tr *ChatTrace) addAssistant(m models.Message, pending map[string]models.ToolCall) {
	for _, tc := range m.ToolCalls {
		pending[tc.ID] = tc
	}
	if len(m.ToolCalls) == 0 {
		tr.LastTurnFailed = m.Error != ""
	}
	if len(m.ToolCalls) == 0 && strings.TrimSpace(m.Content) != "" && m.Error == "" {
		tr.FinalAnswer = truncate(tools.RedactSecrets(strings.TrimSpace(m.Content)), traceFinalLimit)
	}
}

func (tr *ChatTrace) addResult(tc models.ToolCall, content string) {
	name := tc.Function.Name
	if name == "" || name == models.ToolAskOwner { // a question to the owner is no step of the job, and an automation has nobody to ask
		return
	}
	if toolResultFailed(content) {
		if !slices.Contains(tr.FailedTools, name) {
			tr.FailedTools = append(tr.FailedTools, name)
		}
		return
	}
	if len(tr.Calls) < maxTraceCalls {
		tr.Calls = append(tr.Calls, TraceCall{Tool: name, Args: truncate(tools.RedactSecrets(tc.Function.Arguments), traceArgLimit)})
	}
	if !slices.Contains(tr.UsedTools, name) {
		tr.UsedTools = append(tr.UsedTools, name)
	}
}

// notRunNotices open what the loop answers for a call it did not make, or whose tool is unavailable.
var notRunNotices = []string{
	prompts.ToolUnavailablePrefix, prompts.ToolCallNotExecutedPrefix, prompts.ToolStoppedPrefix, prompts.ToolRevisionsSpentPrefix, prompts.ToolCallsSuppressedPrompt,
}

// toolResultFailed reads a persisted tool result the way the agent loop wrote it: a JSON object with an "error" (a failed or
// denied call), or a JSON string that is one of the notices the loop writes in place of a result (notRunNotices). Anything else, including a
// success whose text happens to say "error", is a success.
func toolResultFailed(content string) bool {
	var obj map[string]any
	if json.Unmarshal([]byte(content), &obj) == nil {
		_, has := obj["error"]
		return has
	}
	var text string
	if json.Unmarshal([]byte(content), &text) != nil {
		return false
	}
	return slices.ContainsFunc(notRunNotices, func(notice string) bool { return strings.HasPrefix(text, notice) })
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
	s := nonSlug.ReplaceAllString(strings.ToLower(title), "-")
	s = strings.Trim(truncate(strings.Trim(s, "-"), maxSlug), "-")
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

// Suggestion is a trigger the user may take: a kind (SuggestDaily, SuggestFile, SuggestManual) and, for a file trigger, the glob.
type Suggestion struct {
	Kind  string
	Value string
}

// SuggestTrigger reads the user's own words: a folder they named gives "file" with "<folder>/*" (when it passes the same check a saved
// trigger does), a daily hint gives "daily", anything else "manual". It never invents a folder. The user confirms it in the form.
func SuggestTrigger(goals []string) Suggestion {
	for _, g := range goals {
		if m := fileHint.FindStringSubmatch(g); m != nil {
			glob := strings.TrimRight(m[1], "/.") + "/*"
			if validateFileGlob(glob) == nil {
				return Suggestion{Kind: SuggestFile, Value: glob}
			}
		}
	}
	for _, g := range goals {
		if dailyHint.MatchString(g) {
			return Suggestion{Kind: SuggestDaily}
		}
	}
	return Suggestion{Kind: SuggestManual}
}
