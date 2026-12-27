package scriptsource

import (
	"regexp"
	"strings"
)

// ReplyKind is what a builder reply holds.
type ReplyKind string

const (
	// ReplyCode is a reply holding a script.
	ReplyCode ReplyKind = "code"
	// ReplyCannot is a reply saying the request cannot be answered.
	ReplyCannot ReplyKind = "cannot"
	// ReplyMalformed is a reply that is neither, so nothing can be run.
	ReplyMalformed ReplyKind = "malformed"
)

// Parsed is what a reply holds.
type Parsed struct {
	Kind   ReplyKind
	Code   string
	Reason string
	// Edits says that the reply held edits of a page and not the whole of it (widgetsource.ParseChange).
	Edits bool
}

// ParseReply reads a model's reply: a fenced script, or a line saying it cannot. A script wins when both are present, so a reply that
// explains itself before the code is still run; text with neither is malformed.
func ParseReply(text string) Parsed {
	if code, ok := scriptBlock(text); ok {
		if !LooksLikeJSON(code) {
			return Parsed{Kind: ReplyCode, Code: code}
		}
		return Parsed{Kind: ReplyMalformed} // a fenced document, not a script: no Python script opens with a brace or a bracket
	}
	for _, line := range strings.Split(answerOf(text), "\n") {
		line = strings.TrimSpace(line)
		if reason, ok := strings.CutPrefix(line, CannotPrefix); ok {
			return Parsed{Kind: ReplyCannot, Reason: strings.TrimSpace(reason)}
		}
	}
	return Parsed{Kind: ReplyMalformed}
}

// thinkBlock is reasoning a server left in the answer's text: nothing in it is the reply.
var thinkBlock = regexp.MustCompile(`(?s)<think>.*?(?:</think>|$)`)

// answerOf is a reply without its reasoning: the marked blocks out, and, when a close is left with no open (a chat template that opens the thinking itself
// sends only the end of it), everything up to that close. A draft script in the reasoning would otherwise be the first python block, and be run.
func answerOf(text string) string {
	text = thinkBlock.ReplaceAllString(text, "")
	if i := strings.LastIndex(text, thinkClose); i >= 0 {
		return text[i+len(thinkClose):]
	}
	return text
}

const thinkClose = "</think>"

// block is one fenced block of a reply: the first word after its opening fence, lower-cased, and the lines it holds.
type block struct {
	lang string
	body string
}

// fencedBlocks reads a reply line by line. An opening fence is a line starting with three backticks and may carry a language word; the closing one is a
// line of only backticks. Reading by line keeps a block of any language (json, text) from pairing its closing fence with the next block's opening one,
// which a pattern over the whole text does. A block never closed is dropped: it is half a script, and half a script is never run.
func fencedBlocks(text string) []block {
	closed, _ := readBlocks(text)
	return closed
}

// readBlocks is the closed blocks of a reply and the one still open at its end, nil when there is none.
func readBlocks(text string) (closed []block, open *block) {
	var cur *block
	var body []string
	for _, line := range strings.Split(text, "\n") {
		t := strings.TrimSpace(line)
		switch {
		case cur == nil && strings.HasPrefix(t, fence):
			fields := strings.Fields(strings.TrimLeft(t, "`"))
			cur = &block{}
			if len(fields) > 0 {
				cur.lang = strings.ToLower(fields[0])
			}
			body = body[:0]
		case cur != nil && strings.Trim(t, "`") == "" && strings.HasPrefix(t, fence):
			cur.body = strings.Join(body, "\n") + "\n"
			closed = append(closed, *cur)
			cur = nil
		case cur != nil:
			body = append(body, line)
		}
	}
	if cur != nil {
		cur.body = strings.Join(body, "\n")
	}
	return closed, cur
}

const fence = "```"

// OpenBlockBytes is how much a reply has written in a block it has not closed, 0 when none is open.
func OpenBlockBytes(text string) int {
	if _, open := readBlocks(answerOf(text)); open != nil {
		return len(open.body)
	}
	return 0
}

// EndsWhole says whether what a reply that was cut short holds can be used: it has a closed block and none left open. An open one may be the real code after
// a quoted piece, or the script of a widget written in three blocks, and text with no fence at all shows no end.
func EndsWhole(text string) bool {
	closed, open := readBlocks(answerOf(text))
	return open == nil && len(closed) > 0
}

// CloseLastBlock closes the block a reply left open. It is for a reply whose model said it was done: it wrote all of its code and forgot the last fence.
// A reply that was cut off must not be given to it.
func CloseLastBlock(text string) string {
	if _, open := readBlocks(answerOf(text)); open == nil {
		return text
	}
	return strings.TrimRight(text, "\n") + "\n" + fence + "\n"
}

// scriptBlock picks the script out of a reply's fenced blocks. The first block marked python wins; failing that, the first unmarked block that does
// not open like JSON: a model that quotes the input's shape in a fence before its script would otherwise have the shape run as the script.
func scriptBlock(text string) (string, bool) {
	var bare string
	var haveBare bool
	for _, b := range fencedBlocks(answerOf(text)) {
		switch b.lang {
		case "python", "py", "python3":
			return b.body, true
		case "":
			if t := strings.TrimSpace(b.body); !haveBare && t != "" && t[0] != '{' && t[0] != '[' {
				bare, haveBare = b.body, true
			}
		}
	}
	return bare, haveBare
}

// LooksLikeJSON says a block opens like a JSON document, which no Python script does.
func LooksLikeJSON(code string) bool {
	t := strings.TrimSpace(code)
	return t != "" && (t[0] == '{' || t[0] == '[')
}

// FenceLanguages names the fenced blocks of a reply in order, by their language word ("bare" for none), for a trace: which block was picked is the
// question a failed build asks next. Reasoning in <think> is left out, as ParseReply leaves it.
func FenceLanguages(text string) string {
	var langs []string
	for _, b := range fencedBlocks(answerOf(text)) {
		if b.lang == "" {
			langs = append(langs, "bare")
		} else {
			langs = append(langs, b.lang)
		}
	}
	return strings.Join(langs, ",")
}

// ParseMarkupReply is ParseReply for a builder that writes a widget (ADR-0159): the longest block marked html (a model that explains itself quotes short
// pieces beside the whole), else the first block of another name that opens like markup, else a whole reply that is markup with no fence around it.
// Styles and script a model put in blocks of their own are joined to it.
func ParseMarkupReply(text string) Parsed {
	if code := markupBlock(answerOf(text)); code != "" {
		return Parsed{Kind: ReplyCode, Code: code}
	}
	if parsed := ParseReply(text); parsed.Kind == ReplyCannot {
		return parsed
	}
	return Parsed{Kind: ReplyMalformed}
}

func markupBlock(answer string) string {
	var html, other string
	blocks := fencedBlocks(answer)
	for _, b := range blocks {
		switch {
		case b.lang == "html" && strings.TrimSpace(b.body) != "":
			if len(b.body) > len(html) {
				html = b.body
			}
		case other == "" && opensLikeMarkup(b.body):
			other = b.body
		}
	}
	if html != "" {
		return joinParts(html, blocks)
	}
	if other != "" {
		return joinParts(other, blocks)
	}
	whole := strings.TrimSpace(answer)
	if !strings.Contains(whole, fence) && opensLikeMarkup(whole) && strings.HasSuffix(whole, ">") {
		return whole + "\n"
	}
	return ""
}

// joinParts adds the styles and the script a model wrote in css and js blocks beside its markup, when the markup has none of its own: small models split a
// page into its three languages whatever they are asked, and the markup alone does nothing.
func joinParts(markup string, blocks []block) string {
	hasStyle, hasScript := strings.Contains(markup, "<style"), strings.Contains(markup, "<script")
	var style, script string
	for _, b := range blocks {
		switch b.lang {
		case "css":
			style += b.body
		case "js", "javascript":
			script += b.body
		}
	}
	if style != "" && !hasStyle {
		markup = "<style>\n" + style + "</style>\n" + markup
	}
	if script != "" && !hasScript {
		markup += "<script>\n" + script + "</script>\n"
	}
	return markup
}

func opensLikeMarkup(s string) bool { return strings.HasPrefix(strings.TrimSpace(s), "<") }
