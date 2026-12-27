package widgetsource

import "regexp"

// A widget may run without a fault and still lack what was asked for (conv_20261223101015: "text input + preset dropdown" came with the list alone). What it
// should do is for the owner to see on the card; that a control the request names is there at all can be read from the code. The words are English ones, as
// the chat model writes most requests in; a request in another language is not checked. A control made in an unusual way costs a second ask, never a refusal.

// control is a control a request may name, and what in the code shows that the widget has it.
type control struct {
	name    string
	named   *regexp.Regexp
	present func(code string) bool
}

// mention is a pattern for a control's words, with what clears the mention in its groups: a word before it that says it is not wanted, or an "or" on
// either side, which leaves the choice to the builder.
func mention(words string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)(\b(?:no|not|without|never|instead of|rather than|or)\s+(?:\w+\s+){0,2})?\b(?:` + words + `)\b(\s+or\b)?`)
}

var (
	inputTag = regexp.MustCompile(`(?i)<input\b[^>]*>`)
	// notTyped is an input nobody types into.
	notTyped = regexp.MustCompile(`(?i)\btype\s*=\s*["']?(?:range|checkbox|radio|button|submit|reset|color|file|image|hidden)\b`)
	// typedElsewhere is typing without an input tag in the markup: another element, one the script makes, or the keys themselves.
	typedElsewhere = regexp.MustCompile(`(?i)<textarea\b|\bcontenteditable\b|\bcreateElement\(\s*["'](?:input|textarea)|\bkey(?:down|press|up)\b`)
)

var controls = []control{
	{"text box", mention(`(?:text|input)[ -]?(?:input|box|field|area)(?:e?s)?|(?:user|owner|you|i|to|can)\s+types?`), takesTyping},
	{"slider", mention(`sliders?`), regexp.MustCompile(`(?i)\brange\b|slider|\bpointer(?:down|move)\b`).MatchString},
	{"dropdown", mention(`drop[ -]?downs?`), regexp.MustCompile(`(?i)<select\b|\binputs\.choice\b|\bcreateElement\(\s*["']select|\blistbox\b|<datalist\b|drop-?down`).MatchString},
	{"checkbox", mention(`check[ -]?box(?:es)?`), regexp.MustCompile(`(?i)check-?box|\binputs\.switch\b`).MatchString},
}

func takesTyping(code string) bool {
	for _, tag := range inputTag.FindAllString(code, -1) {
		if !notTyped.MatchString(tag) {
			return true
		}
	}
	return typedElsewhere.MatchString(code)
}

// asks says whether the request wants the control: one mention that nothing clears is enough.
func (c control) asks(request string) bool {
	for _, m := range c.named.FindAllStringSubmatch(request, -1) {
		if m[1] == "" && m[2] == "" {
			return true
		}
	}
	return false
}

// missing is the problem of each control the request names and the code, its comments blanked, does not have. A change is not held to it: its words say what
// differs ("remove the slider"), not what the widget has.
func (a Ask) missing(live string) []string {
	if a.Previous != "" {
		return nil
	}
	var out []string
	for _, c := range controls {
		if c.asks(a.Request) && !c.present(live) {
			out = append(out, "it has no "+c.name+", which was asked for")
		}
	}
	return out
}
