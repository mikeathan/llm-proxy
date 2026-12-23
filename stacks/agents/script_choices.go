package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/sdk"
)

// Lists of a script over MCP calls (ADR-0162). The script keeps the values, approved with its calls at the step-up save; its tool takes only an option's
// words, and a panel on it offers the same words. The calls hold the first option, so the script is built, previewed and run without a pick as ever.

// checkCallChoices holds a proposal's lists to their shape, and each to an argument of a call.
func checkCallChoices(choices []panels.Choice, calls []scriptCall) *stacksdk.ToolResult {
	if err := panels.ValidateChoices(choices); err != nil {
		res := refuse("%s", strings.TrimPrefix(err.Error(), panels.ErrInvalid.Error()+": "))
		return &res
	}
	for _, c := range choices {
		if !slices.ContainsFunc(calls, func(sc scriptCall) bool { return c.Sets(sc.Args) }) {
			res := refuse("the choice %q changes no call: put its argument %q in the args of each call it changes, with the value of its first option", c.Label, c.Name)
			return &res
		}
	}
	return nil
}

// optionsTimeUp is the refusal of a draft whose options could not all be tried in time. It blames no option: the one that was being tried may be right.
const optionsTimeUp = "the time to try every option ran out before all of them answered: offer fewer options, or fewer calls that follow the list, and propose again"

// tryCallOptions makes the calls each option after the first changes, once, and refuses the build when one cannot give the values the request needs: the
// owner would otherwise find a device that does not exist by picking it, minutes later.
func (s *Stack) tryCallOptions(ctx context.Context, t *toolsState, set settings, choices []panels.Choice, calls []scriptCall) *stacksdk.ToolResult {
	ctx, cancel := context.WithTimeout(ctx, resolveTimeout)
	defer cancel()
	for i, c := range choices {
		changed := slices.DeleteFunc(slices.Clone(calls), func(sc scriptCall) bool { return !c.Sets(sc.Args) })
		for n := 1; n < len(c.Options); n++ {
			at := make([]int, len(choices))
			at[i] = n
			if _, refused := s.callsAnswers(ctx, t, set, pickedCalls(choices, changed, at)); refused != nil {
				if ctx.Err() != nil {
					res := refuse(optionsTimeUp)
					return &res
				}
				refused.Text += fmt.Sprintf(" This was with %s = %q: correct that option's value or leave it out.", stacksdk.CleanText(c.Label, 40), stacksdk.CleanText(c.Options[n].Label, 40))
				return refused
			}
		}
	}
	return nil
}

// pickedCalls is the calls with an option of each list put in; the given ones are unchanged.
func pickedCalls(choices []panels.Choice, calls []scriptCall, at []int) []scriptCall {
	out := slices.Clone(calls)
	for i := range out {
		out[i].Args = panels.PickArgs(choices, out[i].Args, at)
	}
	return out
}

// choicesSchema is the input schema of a script's tool: an argument for each list, taking its options' words. A script without lists takes nothing.
func choicesSchema(choices []panels.Choice) json.RawMessage {
	props := map[string]any{}
	for _, c := range choices {
		words := make([]string, 0, len(c.Options))
		for _, o := range c.Options {
			words = append(words, o.Label)
		}
		props[c.Name] = map[string]any{"type": "string", "description": c.Label, "enum": words}
	}
	out, err := json.Marshal(map[string]any{"type": "object", "properties": props})
	if err != nil {
		return json.RawMessage(`{"type":"object","properties":{}}`)
	}
	return out
}

// pickedOptions reads which option of each list a call of the script's tool names; one it does not name is the first. An argument or an option the script
// does not have is refused: it was made for other code, and running anyway would show one thing under another's name.
func pickedOptions(choices []panels.Choice, args json.RawMessage) (at []int, why string) {
	named := map[string]any{}
	if len(args) > 0 && json.Unmarshal(args, &named) != nil {
		return nil, "the arguments must be an object with an option of each list"
	}
	at = make([]int, len(choices))
	for i, c := range choices {
		word, given := named[c.Name]
		if !given {
			continue
		}
		at[i] = slices.IndexFunc(c.Options, func(o panels.Option) bool { return o.Label == word })
		if at[i] < 0 {
			return nil, "this script no longer has an option the panel asks for: remove the panel and add the script to the dashboard again"
		}
		delete(named, c.Name)
	}
	if len(named) > 0 {
		return nil, "this script no longer has a list the panel offers: remove the panel and add the script to the dashboard again"
	}
	return at, ""
}

// takesPicks says a script with these lists runs with every option its panel's pieces may ask for.
func takesPicks(choices, offered []panels.Choice, pieces []panels.Piece) bool {
	runs := func(at []int) bool {
		return !slices.ContainsFunc(pieces, func(pc panels.Piece) bool {
			_, why := pickedOptions(choices, panels.PickArgs(offered, pc.Args, at))
			return why != ""
		})
	}
	if !runs(nil) {
		return false
	}
	for i, c := range offered {
		for n := 1; n < len(c.Options); n++ {
			at := make([]int, len(offered))
			at[i] = n
			if !runs(at) {
				return false
			}
		}
	}
	return true
}

// panelChoices is the lists of a panel on a script: the same words, each standing for itself, since the script holds the values.
func panelChoices(choices []panels.Choice) []panels.Choice {
	var out []panels.Choice
	for _, c := range choices {
		options := make([]panels.Option, 0, len(c.Options))
		for _, o := range c.Options {
			options = append(options, panels.Option{Label: o.Label})
		}
		out = append(out, panels.Choice{Name: c.Name, Label: c.Label, Options: options})
	}
	return panels.NormalChoices(out)
}

// firstOptions is the arguments of a piece on the first option of each list, or none.
func firstOptions(choices []panels.Choice) json.RawMessage {
	if len(choices) == 0 {
		return nil
	}
	args := map[string]json.RawMessage{}
	for _, c := range choices {
		args[c.Name] = c.Options[0].Value
	}
	out, err := json.Marshal(args)
	if err != nil {
		return nil
	}
	return out
}

// choicesHint tells the builder the input is one of several, so it does not write the one it sees into the code. It names the lists, never an option.
func choicesHint(choices []panels.Choice) string {
	if len(choices) == 0 {
		return ""
	}
	words := make([]string, 0, len(choices))
	for _, c := range choices {
		words = append(words, stacksdk.CleanText(c.Label, 30))
	}
	return " The owner changes what this input is about from a list (" + strings.Join(words, ", ") + "): compute from whatever is in it, and never write in the code or the answer which one it is."
}
