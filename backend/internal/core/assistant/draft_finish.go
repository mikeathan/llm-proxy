// draft_finish.go — the panel a chat was asked for does not depend on the model (ADR-0177). The owner's own words go to propose_panel before the model is asked,
// which drafts what they name outright, and once more when the model made none: it then drafts what they fit or says what to ask. So the run ends on a card, on a
// question, or on our own "nothing was drafted".
package assistant

import (
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	stacksdk "llm-proxy-stacks/sdk"

	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/assistant/toolpolicy"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/models"
)

// maxFailedDrafts is how many refused drafts a run may have before the code makes the panel: a small model that was corrected twice goes on to other tools.
const maxFailedDrafts = 2

// maxIdleReads is how many calls of other tools in a row a run for a panel may make that bring nothing new, before the owner is asked instead.
const maxIdleReads = 4

// maxDraftingTime is how long the model may work on a panel before the code settles it: LFM2.5 24B went round for five to nine minutes when nothing here had what was
// asked for (2026-12-24). Only the model's own turns count, never a tool's or the owner's, and not the first, which may have waited for the model to be loaded.
const maxDraftingTime = 3 * time.Minute

// fileWork is a request that also has work in files or the terminal, where many such calls in a row are right.
var fileWork = regexp.MustCompile(`(?i)\b(files?|folders?|director(y|ies)|terminal|commands?|scripts?|code|repo(sitory)?|project|bugs?|logs?)\b|\w/\w|\w\.(go|py|js|ts|vue|sh|md|json|csv|txt|ya?ml)\b`)

// ownCall is a call the code makes itself. Its id is unlike any other of the chat: a result is found by it.
func ownCall(tool, args string) proxy.ToolCall {
	return proxy.ToolCall{ID: ownCallPrefix + uuid.NewString()[:8], Type: "function", Function: proxy.FunctionCall{Name: tool, Arguments: args}}
}

const ownCallPrefix = "own_"

// ownerWords is what the owner asked for in this chat and what they answered to the questions since, oldest first. latest is their last message as they typed it,
// which the history has with our notes under it; "" when nobody gave it.
func ownerWords(history []proxy.Message, latest string) (request string, answers []string) {
	for i := len(history) - 1; i >= 0; i-- {
		m := history[i]
		if m.Role == proxy.UserRole && !IsAgentControlMessage(m) {
			if request != "" {
				answers = append(answers, request)
			}
			if request = m.Content; latest != "" {
				request, latest = latest, ""
			}
			if !answersQuestion(history[:i]) || declines(request) {
				break
			}
		}
	}
	slices.Reverse(answers)
	return strings.TrimSpace(request), answers
}

// declines says that an answer is none: the owner has given the panel up.
func declines(answer string) bool {
	answer = strings.ToLower(strings.TrimSpace(answer))
	return slices.ContainsFunc([]string{"never mind", "nevermind", "cancel", "forget it", "forget about", "no thanks", "no, thanks", "no thank", "stop", "leave it", "don't", "nothing"}, func(w string) bool {
		return strings.HasPrefix(answer, w)
	}) || strings.Trim(answer, " .!") == "no"
}

// answersQuestion says whether the turn before a message ended in a question to the owner.
func answersQuestion(before []proxy.Message) bool {
	for _, m := range slices.Backward(before) {
		if m.Role == proxy.UserRole && !IsAgentControlMessage(m) {
			return false
		}
		if slices.ContainsFunc(m.ToolCalls, func(tc proxy.ToolCall) bool { return tc.Function.Name == models.ToolAskOwner }) {
			return true
		}
	}
	return false
}

// wantsPanel says whether this run was to make a panel and has not: it tried to, or the owner asked for one.
func (s *runSession) wantsPanel() bool {
	a := s.agent
	tried, open := a.drafts.unfinished()
	if !open || !a.attendedWebChat(s.ctx) {
		return false
	}
	if a.drafts.modelTried() {
		return isPanelTool(tried) && !a.drafts.changesSaved() || a.job == toolpolicy.JobPanel || asksForPanel(s.request)
	}
	// An answer to our question that names nothing, and no try by the model: the owner may have gone on to something else, and its answer stands.
	return len(s.answers) == 0 && (a.job == toolpolicy.JobPanel || asksForPanel(s.request))
}

// draftingIsStuck says whether the model has had its tries: refused more than once, stopped from calling the tool, or going round other tools for nothing.
// Looking through files is no way to a panel either.
func (s *runSession) draftingIsStuck() bool {
	tried, _ := s.agent.drafts.unfinished()
	return s.agent.drafts.failures() >= maxFailedDrafts || s.agent.drafts.idleReads() >= maxIdleReads || s.agent.drafts.asideReads() >= maxIdleReads && !fileWork.MatchString(s.request) || s.agent.drafts.isBlocked() || tried != "" && s.agent.toolFailure.stopped(tried) || s.draftedLongEnough()
}

// timeTurn runs one turn of the model and adds its time to the run's.
func (s *runSession) timeTurn(turn func()) {
	started := s.agent.now()
	turn()
	if s.steps > 1 {
		s.modelTime += s.agent.now().Sub(started)
	}
}

func (s *runSession) draftedLongEnough() bool {
	return s.modelTime >= maxDraftingTime && !fileWork.MatchString(s.request)
}

// endOfRedrafts ends a run that has its card and goes on changing it past the time for it. The card stands, and the owner is asked to look at it.
func (s *runSession) endOfRedrafts() (done bool, reply string, err error) {
	a := s.agent
	if !s.draftedLongEnough() || a.drafts.panelCards() < 2 || !a.attendedWebChat(s.ctx) {
		return false, "", nil
	}
	a.deps.Logger.Warn("the model kept changing its panel, ending on the cards it has made", "cards", a.drafts.panelCards(), "model_time", s.modelTime)
	reply, _, err = s.completeWith(s.say(prompts.PanelAsLastDrafted))
	return true, reply, err
}

// draftFirst makes the panel of a run before its model is asked, where the owner's words leave nothing open: the card, or the question, is there at once and is
// the same every time. Where they do leave something open, the model starts with what fits them, each with the call that shows it.
func (s *runSession) draftFirst() (reply string, ok bool) {
	a := s.agent
	if a.job != toolpolicy.JobPanel && !asksForPanel(s.request) && asksForLess(s.request) {
		s.narrows = ownPanelBefore(s.history)
	}
	if !a.attendedWebChat(s.ctx) || a.job != toolpolicy.JobPanel && !asksForPanel(s.request) && s.narrows == nil || !a.Offers(s.ctx, stacksdk.ProposePanelTool) {
		return "", false
	}
	return s.draftFromWords(true)
}

// ownPanelBefore is the owner's words that the chat's last turn made a card from without its model, or nil: only of such a card is it known what it shows.
func ownPanelBefore(history []proxy.Message) (words map[string]any) {
	at := lastOwnerMessage(history)
	if at < 1 || history[at-1].Role != proxy.AssistantRole || history[at-1].Content != prompts.PanelReady {
		return nil
	}
	for _, m := range slices.Backward(history[:at]) {
		if len(m.ToolCalls) == 0 {
			if m.Role == proxy.UserRole {
				return nil
			}
			continue
		}
		tc := m.ToolCalls[len(m.ToolCalls)-1]
		if tc.Function.Name != stacksdk.ProposePanelTool || !strings.HasPrefix(tc.ID, ownCallPrefix) || json.Unmarshal([]byte(tc.Function.Arguments), &words) != nil {
			return nil
		}
		delete(words, stacksdk.OwnerFirstArg)
		delete(words, stacksdk.OwnerChangeArg)
		if words[stacksdk.OwnerSeenArg] != nil { // that card was made of what the model had read
			return nil
		}
		return words
	}
	return nil
}

// lastOwnerMessage is the index of the owner's latest message, -1 without one.
func lastOwnerMessage(history []proxy.Message) int {
	for i, m := range slices.Backward(history) {
		if m.Role == proxy.UserRole && !IsAgentControlMessage(m) {
			return i
		}
	}
	return -1
}

// finishDraft makes the panel of a run whose model did not, once. ok is false when that made nothing to end on; the run then ends as it would have.
func (s *runSession) finishDraft() (reply string, ok bool) {
	a := s.agent
	if !s.wantsPanel() || !a.drafts.finishOnce() || !a.Offers(s.ctx, stacksdk.ProposePanelTool) {
		return "", false
	}
	a.deps.Logger.Warn("the model made no panel, finishing it from the owner's words", "failed_drafts", a.drafts.failures(), "answers", len(s.answers))
	a.toolFailure.forgive(stacksdk.ProposePanelTool)
	return s.draftFromWords(false)
}

// draftFromWords calls propose_panel with the owner's words, as a step like any other: the guardrails see it, and so does the owner. ok says that it left a last message.
func (s *runSession) draftFromWords(first bool) (reply string, ok bool) {
	a := s.agent
	words := map[string]any{stacksdk.OwnerRequestArg: s.request, stacksdk.OwnerAnswersArg: s.answers}
	if s.narrows != nil {
		words = maps.Clone(s.narrows)
		words[stacksdk.OwnerChangeArg] = s.request
	}
	if first {
		words[stacksdk.OwnerFirstArg] = true
	} else if told := a.drafts.toldCalls(); len(told) > 0 {
		words[stacksdk.OwnerSeenArg] = told
	}
	args, err := json.Marshal(words)
	if err != nil {
		return "", false
	}
	tc := ownCall(stacksdk.ProposePanelTool, string(args))
	turn := proxy.Message{Role: proxy.AssistantRole, ToolCalls: []proxy.ToolCall{tc}}
	s.history = append(s.history, turn)
	if _, err := a.executeSingleToolStep(s.ctx, tc, &s.history, &sync.Mutex{}); err != nil {
		a.deps.Logger.Warn("no panel could be made from the owner's words", "error", err)
	}
	a.notify(EventMessage, turn)
	if s.silent && !a.drafts.hasCard() {
		return "", false
	}
	if reply, ok = s.tellDraftReply(); ok {
		return reply, true
	}
	if _, open := a.drafts.unfinished(); open {
		return "", false
	}
	if !a.drafts.madePanel() {
		return s.say(prompts.ScriptBuilding), true
	}
	return s.say(prompts.PanelReady), true
}

// endUnfinishedDraft is finishDraft as the end of a turn.
func (s *runSession) endUnfinishedDraft() (done bool, reply string, err error) {
	reply, ok := s.finishDraft()
	if !ok {
		return false, "", nil
	}
	reply, _, err = s.completeWith(reply)
	return true, reply, err
}

// tellDraftReply gives the owner what a drafting tool said instead of a draft, as the chat's own question where it has choices and this profile may ask.
func (s *runSession) tellDraftReply() (reply string, ok bool) {
	said := s.agent.drafts.takeReply()
	if said == nil || !s.agent.config.Profile.MayAsk || !s.agent.attendedWebChat(s.ctx) {
		return "", false
	}
	raw, err := json.Marshal(map[string]any{"question": said.Text, "choices": said.Choices})
	if err != nil {
		return "", false
	}
	q := ownerQuestion{question: oneLine(said.Text)}
	if len(said.Choices) > 0 {
		if q, err = parseOwnerQuestion(string(raw)); err != nil {
			s.agent.deps.Logger.Warn("a stack's question cannot be shown", "error", err)
			return "", false
		}
	}
	s.agent.asked = &q
	s.recordAsked(string(raw))
	return s.say(q.text()), true
}

// recordAsked writes a question of ours as the ask_owner call it stands for: the web chat draws its buttons from that step, and the next run finds by it that
// the owner's message is an answer.
func (s *runSession) recordAsked(args string) {
	a := s.agent
	tc := ownCall(models.ToolAskOwner, args)
	turn := proxy.Message{Role: proxy.AssistantRole, ToolCalls: []proxy.ToolCall{tc}}
	s.history = append(s.history, turn)
	a.notifyToolCall(tc)
	a.appendToolResult(&s.history, tc, ownerAskedResult)
	a.notifyToolResult(tc.ID, tc.Function.Name, ownerAskedResult)
	a.notify(EventMessage, turn)
}

// say is a last message of our own.
func (s *runSession) say(text string) string {
	msg := proxy.Message{Role: proxy.AssistantRole, Content: text}
	s.history = append(s.history, msg)
	s.agent.notify(EventMessage, msg)
	return text
}
