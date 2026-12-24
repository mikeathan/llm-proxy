// propose_combined.go — what a chat had read is still what was asked for when its model drafts something else (ADR-0177). The calls that answered are matched with the
// owner's words: one that has them all is the panel, several that share them out are one panel, and a share or an average of them is a script.
package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"llm-proxy-stacks/agents/panels"
	stacksdk "llm-proxy-stacks/sdk"
)

// workedWords ask for a value that no answer holds and that is worked out of several.
var workedWords = wordSet(`share percent percentage ratio fraction proportion average mean difference sum total combined compared versus vs`)

// joiningWords put readings side by side and name none.
var joiningWords = wordSet(`each per every both together`)

// seenReading is a call of this chat that gave data, read again now.
type seenReading struct {
	call stacksdk.SeenCall
	args map[string]any
	from string // the server's name
	// named is the words of the call itself, and said those of its answer and of what the tool says it reads.
	named, answered, said []string
}

// fromChat is the plan that the calls of this run make for the owner's words, latest first. A small model reads the garden's humidity and then drafts the weather
// (LFM2.5 24B, 2026-12-23), or reads three devices and drafts one: what it found is still what was asked for.
func (s *Stack) fromChat(ctx context.Context, t *toolsState, set settings, ask ownerAsk) (plan ownerPlan, ok bool) {
	words := wordsOf(ask.Request)
	if len(words) == 0 || len(ask.Answers) > 0 {
		return ownerPlan{}, false
	}
	readings := s.seenReadings(ctx, t, set, ask.Seen)
	if picks := wholeReadings(readings, words, ask); len(picks) > 0 {
		return ownerPlan{picks: picks}, true
	}
	return sharedOut(readings, words, ask)
}

// seenReadings reads the calls again, latest first. A tool that may act is never taken, since a panel calls its tool by itself.
func (s *Stack) seenReadings(ctx context.Context, t *toolsState, set settings, seen []stacksdk.SeenCall) (out []seenReading) {
	data := panelData(t, set)
	names, hidden := readable(data, set.MCPServers), panelsOnly(set)
	data = slices.DeleteFunc(slices.Clone(data), func(tl stacksdk.DynamicTool) bool {
		return !names[tl.Name] || hidden[tl.Name] || isCoreRead(tl.Name) || !onlyReads(tl)
	})
	ctx, cancel := context.WithTimeout(ctx, resolveTimeout)
	defer cancel()
	for _, c := range slices.Backward(seen) {
		at := slices.IndexFunc(data, func(tl stacksdk.DynamicTool) bool { return tl.Name == c.Tool })
		if at < 0 {
			continue
		}
		c, answer, read := s.readAsAsked(ctx, c)
		var args map[string]any
		if !read || json.Unmarshal(c.Args, &args) != nil {
			continue
		}
		named := splitWords(strings.ReplaceAll(bareTool(c.Tool)+" "+string(c.Args), "_", " "))
		answered := append(slices.Clone(named), splitWords(strings.ReplaceAll(answer, "_", " "))...)
		out = append(out, seenReading{call: c, args: args, from: data[at].Source, named: named, answered: answered, said: append(slices.Clone(answered), splitWords(data[at].Description)...)})
	}
	return out
}

// wholeReadings is the latest call that was made for the owner's words and whose answer has them all, with those like it for another thing of the same words: a home
// with two bedrooms has two bedroom temperatures. A list that only mentions every name was not asked with any, and is no reading.
func wholeReadings(readings []seenReading, words []string, ask ownerAsk) (picks []readThing) {
	var of [][]string
	for _, r := range readings {
		about := r.about(words)
		switch {
		case len(without(words, r.answered)) > 0 || len(without(words, r.named)) == len(words) || len(picks) == maxScriptCalls:
			continue
		case len(picks) > 0 && (r.call.Tool != picks[0].tool || len(about) == 0 || slices.ContainsFunc(of, func(had []string) bool { return slices.Equal(had, about) })):
			continue
		}
		of = append(of, about)
		picks = append(picks, r.thing(words, ask))
	}
	if len(picks) > 1 {
		for i := range picks {
			picks[i].title += " (" + strings.Join(of[i], ", ") + ")"
		}
	}
	return picks
}

// about is the texts of the call's arguments that have one of the words: the things it asked for.
func (r seenReading) about(words []string) (texts []string) {
	for _, v := range r.args {
		if text, ok := v.(string); ok && len(without(words, splitWords(text))) < len(words) {
			texts = append(texts, text)
		}
	}
	slices.Sort(texts)
	return texts
}

// sharedOut is the calls that have the owner's words between them, each asked with a word that no later one was. Every word has to be in one of them, so nothing that was not
// found is left out of a panel in silence.
func sharedOut(readings []seenReading, words []string, ask ownerAsk) (plan ownerPlan, ok bool) {
	words = slices.DeleteFunc(slices.Clone(words), func(w string) bool { return joiningWords[w] })
	open := slices.DeleteFunc(slices.Clone(words), func(w string) bool { return workedWords[w] })
	works := len(open) < len(words)
	least := 2
	if works && slices.ContainsFunc(open, isNumber) { // "a share of 3000 W": the other half is in the words themselves
		least, open = 1, slices.DeleteFunc(open, func(w string) bool { return isNumber(w) || len(w) == 1 })
	}
	unnamed, unsaid := open, open
	for _, r := range readings {
		mine := without(unnamed, without(unnamed, r.named))
		if len(mine) == 0 {
			continue
		}
		has := r.answered
		if works { // a script is given the whole answer, and what the tool says of it: a "free_gb" is free space
			has = r.said
		}
		unnamed, unsaid = without(unnamed, r.named), without(unsaid, has)
		plan.picks = append(plan.picks, r.thing(mine, ask))
		plan.worked = append(plan.worked, r.call)
	}
	if len(plan.picks) < least || len(plan.picks) > maxScriptCalls || len(unsaid) > 0 {
		return ownerPlan{}, false
	}
	slices.Reverse(plan.picks) // as the chat read them
	slices.Reverse(plan.worked)
	if works {
		plan.picks = nil // the values beside each other are not what was asked
	} else {
		plan.worked = nil
	}
	return plan, true
}

func isNumber(w string) bool {
	_, err := strconv.ParseFloat(w, 64)
	return err == nil
}

// workedTitles are what a title promises that is worked out of others, each with the names in an answer that may be one. "Share price" is none: sharePrice takes it out first.
var workedTitles = []struct{ title, key *regexp.Regexp }{
	{regexp.MustCompile(`(?i)\b(ratio|proportion)\b`), regexp.MustCompile(`(?i)ratio|proportion`)},
	{regexp.MustCompile(`(?i)\bshare\b|\b(percentage|percent|fraction) of\b|% of\b`), regexp.MustCompile(`(?i)percent|pct|share|fraction|proportion`)},
	{regexp.MustCompile(`(?i)\bdifference between\b`), regexp.MustCompile(`(?i)diff|delta`)},
}

var sharePrice = regexp.MustCompile(`(?i)\bshare (price|value|holder|index)`)

// promised is what a title promises to be worked out, and the names of values that keep it.
func promised(title string) (words string, key *regexp.Regexp) {
	title = sharePrice.ReplaceAllString(title, "")
	for _, w := range workedTitles {
		if words = w.title.FindString(title); words != "" {
			return words, w.key
		}
	}
	return "", nil
}

// unworkedTitle refuses a draft that calls a plain reading a share or a ratio: "Share of 3000 W" was drawn as 116, the power itself (LFM2.5 24B, 2026-12-24). It hands over the call
// that has a script work the value out, where one can be built.
func unworkedTitle(p panels.Panel, scripts bool) string {
	title, key := promised(p.Title)
	var calls []stacksdk.SeenCall
	for _, pc := range p.Pieces {
		if title == "" {
			title, key = promised(pc.Title)
		}
		if !slices.ContainsFunc(calls, func(c stacksdk.SeenCall) bool { return c.Tool == pc.Tool && string(c.Args) == string(pc.Args) }) {
			calls = append(calls, stacksdk.SeenCall{Tool: pc.Tool, Args: pc.Args})
		}
	}
	if title == "" || slices.ContainsFunc(p.Pieces, func(pc panels.Piece) bool { return worksOut(pc, key) }) {
		return ""
	}
	msg := fmt.Sprintf("The title promises a value to be worked out (%q), and the panel would only show the readings under that name. ", title)
	call, err := json.Marshal(map[string]any{"request": p.Title, "calls": calls[:min(len(calls), maxScriptCalls)]})
	if !scripts || err != nil {
		return msg + "A panel cannot work values out: name the readings for what they are, or tell the owner"
	}
	return msg + "Have a script work it out: " + ProposeScriptTool + " " + string(call) + ", with every reading it needs in calls and the owner's own words as the request"
}

var (
	percentKey = regexp.MustCompile(`(?i)(?:^|[._])(?:percent|percentage|pct)$`)
	amountUnit = regexp.MustCompile(`(?:\(|\bin )(?:[KMGT]i?B|k?Wh?|°C)\b`)
)

// percentAsAmount refuses a percentage that is called an amount: "Total used space (GB)" was drawn from used_percent (LFM2.5 24B, 2026-12-24), and the number looks right.
func percentAsAmount(p panels.Panel) string {
	for _, pc := range p.Pieces {
		if percentKey.MatchString(pc.Path) && (amountUnit.MatchString(pc.Title) || amountUnit.MatchString("("+pc.Unit+" ")) {
			return fmt.Sprintf("%q is a percentage, and the piece %q calls it an amount. Show the value that has the amount, if the answer holds one, or call this one a percentage; if it is not what the owner asked for, tell them so",
				pc.Path, stacksdk.CleanText(pc.Title, 60))
		}
	}
	return ""
}

// worksOut says whether a piece may well show such a value: a script made it, or the answer calls it one. A unit of "%" says nothing, since the model writes it.
func worksOut(pc panels.Piece, key *regexp.Regexp) bool {
	if strings.HasPrefix(pc.Tool, ScriptToolPrefix) || key.MatchString(pc.Path+" "+pc.Value) {
		return true
	}
	return slices.ContainsFunc(pc.Columns, func(c panels.Column) bool { return key.MatchString(c.Path) })
}

// thing is the call as something a panel can show, called by the owner's words for it.
func (r seenReading) thing(words []string, ask ownerAsk) readThing {
	title := strings.Join(asSpoken(words, ask), " ")
	first, size := utf8.DecodeRuneInString(title)
	return readThing{tool: r.call.Tool, args: r.args, title: string(unicode.ToUpper(first)) + title[size:], label: bareTool(r.call.Tool) + " (" + r.from + ")"}
}

// scriptOf starts the build of a value that is worked out of the calls, in the owner's words. ok is false where there is none to build; one that could not be
// started is told as that, since the readings were found.
func (s *Stack) scriptOf(ctx context.Context, t *toolsState, set settings, calls []stacksdk.SeenCall, ask ownerAsk) (res stacksdk.ToolResult, ok bool) {
	if len(calls) == 0 || !scriptable(t, set) {
		return stacksdk.ToolResult{}, false
	}
	args, err := json.Marshal(map[string]any{"request": ask.Request, "calls": calls})
	if err != nil {
		return stacksdk.ToolResult{}, false
	}
	if res = s.proposeScript(ctx, t, set, args); res.Corrective { // the chat has read these answers
		res = s.proposeScript(ctx, t, set, args)
	}
	if res.IsError {
		return draftReply(stacksdk.DraftReply{Text: "Your request has to be worked out by a script, and its build could not be started. " + ownReason(res.Text)}), true
	}
	return res, true
}
