package widgetsource

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// ignoresReadings is the problem of a widget that was given readings and never looks at them.
const ignoresReadings = `it never uses its readings: listen for the "readings" event on window`

// maxQuotedRunes is the most of a line the builder is shown again: a widget may be written on one line.
const maxQuotedRunes = 160

type rule struct {
	pattern *regexp.Regexp
	problem string
	// unless is what clears a widget of the rule wherever it stands in the code; nil for a rule with no exception.
	unless *regexp.Regexp
}

var (
	// callsDialog finds a call only where a statement or an expression may start, so that "3 alert(s)" in a text and box.confirm() are none.
	callsDialog = regexp.MustCompile(`\b(?:window|globalThis|self)\s*\.\s*(?:alert|confirm|prompt)\s*\(|(?m:^|[;{(=!?:,&|]|=>|\b(?:else|return|await))[ \t]*(?:alert|confirm|prompt)\(`)
	// ownDialog is a widget that writes a function of that name itself, which does work.
	ownDialog = regexp.MustCompile(`\bfunction\s+(?:alert|confirm|prompt)\b|\b(?:alert|confirm|prompt)\s*(?:=[^=]|\([^()]*\)\s*\{)`)
)

// rules are the things that cannot work in the frame and that a model writes anyway. They are read as text, comments aside, so a string in the script can
// trip one; that costs a second ask and never a refusal.
var rules = []rule{
	{regexp.MustCompile(`(?i)<[a-z][^<>]*\son[a-z]+\s*=\s*["']`), "it uses an inline on...= handler, which does not run: use addEventListener", nil},
	{regexp.MustCompile(`(?i)(?:\b(?:src|href|action|poster)\s*=\s*["']?\s*|url\(\s*["']?\s*)(?:https?:)?//`), "it loads or links to an address on the internet, and there is no network", nil},
	{regexp.MustCompile(`(?i)@import\b|\bimport\s*\(|\bimport\s+[\w{*][^;\n]*\bfrom\b|<script[^>]*\ssrc\s*=`), "it imports a file, and nothing can be loaded", nil},
	{regexp.MustCompile(`\bfetch\s*\(|\bnew\s+(?:XMLHttpRequest|WebSocket|EventSource|SharedWorker|Worker)\b|\bsendBeacon\b`), "it makes a network request or starts a worker, and neither is possible", nil},
	{regexp.MustCompile(`\b(?:localStorage|sessionStorage|indexedDB)\b|\bdocument\.cookie\b`), "it uses browser storage, which fails here: keep state in variables, or in widgetMemory if you were told of it", nil},
	{regexp.MustCompile(`\bdocument\s*\.\s*(?:open|write|writeln)\s*\(`), "it uses document.write, which does not work here: build elements instead", nil},
	{regexp.MustCompile(`(?i)<(?:iframe|frame|object|embed)\b`), "it embeds another page, which is blocked", nil},
	// Bare it is no JavaScript at all and nothing of the script runs; as a text a canvas ignores it and draws in black (both from Qwen3.6 35B and LFM2.5 24B, 2026-12-24).
	{regexp.MustCompile("(?:\\.\\w+|\\b(?:const|let|var)\\s+\\w+)\\s*=\\s*var\\(--|\\b(?:fill|stroke)Style\\s*=\\s*[\"'`]\\s*var\\(--"),
		"it uses a var(--...) colour in the script, which only a style can: read it with getComputedStyle(document.documentElement).getPropertyValue('--text')", nil},
	{callsDialog, "it calls alert, confirm or prompt, which show nothing here: say it or ask it in the widget itself", ownDialog},
}

// Doubt is what the check has against a widget; both texts are empty when nothing was found. Words are the core's own fixed words and line numbers, for the
// owner and the trace. Quoted adds the lines themselves, for the builder that wrote them.
type Doubt struct{ Words, Quoted string }

// Check says why this widget would not work as written, and which control the request names it lacks. What a comment says is not code: a widget that says it cannot use storage uses none.
func (a Ask) Check(code string) Doubt {
	live := blankComments(code)
	var words, quoted []string
	doubt := func(problem string, at []int) {
		if at == nil {
			return
		}
		end := at[1] // the end of the match is on the line that matters: a tag may begin lines above its attribute
		line := 1 + strings.Count(code[:end], "\n")
		words = append(words, fmt.Sprintf("%s (line %d)", problem, line))
		quoted = append(quoted, fmt.Sprintf("%s (line %d: %s)", problem, line, lineAround(code, end)))
	}
	for _, r := range rules {
		if r.unless == nil || !r.unless.MatchString(live) {
			doubt(r.problem, r.pattern.FindStringIndex(live))
		}
	}
	faults := scriptFaults(code, live)
	if a.Experiment {
		faults = append(faults, undeclaredFaults(code, live)...)
	}
	for _, fault := range faults {
		said, shown := fault.doubt(code)
		words, quoted = append(words, said), append(quoted, shown)
	}
	if a.Experiment {
		said, shown := unknownNames(code)
		words, quoted = append(words, said...), append(quoted, shown...)
	}
	doubt(readsEmptyMemory, emptyMemory(live))
	doubt(textPastDrawing, cutText(live))
	if len(a.Readings) > 0 && !strings.Contains(live, "readings") {
		words, quoted = append(words, ignoresReadings), append(quoted, ignoresReadings)
	}
	absent := a.missing(live)
	words, quoted = append(words, absent...), append(quoted, absent...)
	return Doubt{Words: strings.Join(words, "; and "), Quoted: strings.Join(quoted, "; and ")}
}

// lineAt is a line of the code by its number, cut to its start when it is long.
func lineAt(code string, line int) string {
	lines := strings.Split(code, "\n")
	if line > len(lines) {
		return ""
	}
	text := []rune(strings.TrimSpace(lines[line-1]))
	return string(text[:min(len(text), maxQuotedRunes)])
}

// lineAround is the line that holds the byte before end, cut to the part around it when it is long.
func lineAround(code string, end int) string {
	start := strings.LastIndexByte(code[:end], '\n') + 1
	stop := len(code)
	if n := strings.IndexByte(code[end:], '\n'); n >= 0 {
		stop = end + n
	}
	if utf8.RuneCountInString(code[start:stop]) > maxQuotedRunes {
		before, after := []rune(code[start:end]), []rune(code[end:stop])
		before = before[max(0, len(before)-maxQuotedRunes*3/4):]
		after = after[:min(len(after), maxQuotedRunes-len(before))]
		return strings.TrimSpace(string(before) + string(after))
	}
	return strings.TrimSpace(code[start:stop])
}

// The parts of a widget, each with its own comments.
const (
	inMarkup = iota
	inScript
	inStyle
)

// commentScanner blanks comments with spaces. It knows strings, templates and escapes, so an address in one is never taken for a comment; it does not know
// a pattern (/.../) from a division, which at worst leaves a comment in and costs a second ask.
type commentScanner struct {
	code string
	out  []byte
	at   int
	part int
	// texts says that what stands in quotes in a script is blanked too.
	texts bool
}

// blankComments is the code with every comment turned into spaces: each line and each byte stays where it was.
func blankComments(code string) string {
	return (&commentScanner{code: code, out: []byte(code)}).blanked()
}

// blankTexts is the code without its comments and without what stands in quotes in its scripts, the quotes aside.
func blankTexts(code string) string {
	return (&commentScanner{code: code, out: []byte(code), texts: true}).blanked()
}

func (s *commentScanner) blanked() string {
	code := s.code
	for s.at < len(code) {
		switch {
		case s.part == inMarkup:
			s.markup()
		case s.closes():
			s.part = inMarkup
		default:
			s.inside()
		}
	}
	return string(s.out)
}

func (s *commentScanner) has(prefix string) bool {
	return len(s.code)-s.at >= len(prefix) && strings.EqualFold(s.code[s.at:s.at+len(prefix)], prefix)
}

// closes says whether the script or style ends here, which it does wherever its closing tag stands: in a string or a comment too.
func (s *commentScanner) closes() bool {
	return s.part == inScript && s.has("</script") || s.part == inStyle && s.has("</style")
}

func (s *commentScanner) markup() {
	switch {
	case s.has("<!--"):
		s.blankUntil("-->")
	case s.has("<script"):
		s.open(inScript)
	case s.has("<style"):
		s.open(inStyle)
	default:
		s.at++
	}
}

// open moves past an opening tag, whose attributes hold no comment.
func (s *commentScanner) open(part int) {
	s.part = part
	if n := strings.IndexByte(s.code[s.at:], '>'); n >= 0 {
		s.at += n + 1
		return
	}
	s.at = len(s.code)
}

// inside takes one step in a script or a style.
func (s *commentScanner) inside() {
	switch c := s.code[s.at]; {
	case c == '\\':
		s.at += 2
	case s.has("/*"):
		s.blankUntil("*/")
	case s.part == inScript && s.has("//"):
		s.blankUntil("\n")
	case c == '"' || c == '\'' || s.part == inScript && c == '`':
		s.skipString(c)
	default:
		s.at++
	}
}

// skipString moves past a string. A quote that is not closed on its line was none (an apostrophe in a pattern); only a template goes on over lines.
func (s *commentScanner) skipString(quote byte) {
	from := s.at + 1
	if s.texts && s.part == inScript {
		defer func() { s.blank(from, min(s.at, len(s.code))-1) }()
	}
	for s.at++; s.at < len(s.code) && !s.closes(); s.at++ {
		switch c := s.code[s.at]; {
		case c == '\\':
			s.at++
		case c == quote:
			s.at++
			return
		case c == '\n' && quote != '`':
			return
		}
	}
}

// blankUntil blanks up to and with the end mark, or up to the closing tag that ends the script or style first. Line ends stay.
func (s *commentScanner) blankUntil(end string) {
	from := s.at
	for s.at < len(s.code) && !s.closes() {
		if s.at > from && s.has(end) {
			s.at += len(end)
			break
		}
		s.at++
	}
	s.blank(from, s.at)
}

// blank turns the bytes from one place to another into spaces. Line ends stay.
func (s *commentScanner) blank(from, to int) {
	for i := from; i < to; i++ {
		if s.out[i] != '\n' {
			s.out[i] = ' '
		}
	}
}
