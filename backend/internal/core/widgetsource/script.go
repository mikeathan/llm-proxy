package widgetsource

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/evanw/esbuild/pkg/api"
)

// A script with one slip that no parser accepts runs not at all, and a check that looks for known words does not see it (conv_20261225073336: `{ dragRx = 0 }`,
// twice "ready"). So the script is parsed here, as the frame would run it, and never run.

const cannotParse = "its script has a syntax error, so none of it runs"

var (
	// scriptBody is a script and what is in it; one that is not closed goes on to the end, as in a browser.
	scriptBody = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)(?:</script|\z)`)
	scriptType = regexp.MustCompile(`(?i)\btype\s*=`)
	runnable   = regexp.MustCompile(`(?i)\btype\s*=\s*["']?[^"'\s>]*(?:javascript|module)`)
)

// scriptPart is where a script starts: its line in the joined text, and in the widget. Both count from 0.
type scriptPart struct{ joined, widget int }

// joinScripts is the text the frame runs (widgetframe/shell.js, show) and where each script of it stands. Where the scripts are is read from live, which has
// no comments; their text is the code's own, since the blanking may take a pattern for a comment.
func joinScripts(code, live string) (string, []scriptPart) {
	var bodies []string
	var parts []scriptPart
	line := 0
	for _, m := range scriptBody.FindAllStringSubmatchIndex(live, -1) {
		if attrs := live[m[2]:m[3]]; scriptType.MatchString(attrs) && !runnable.MatchString(attrs) {
			continue
		}
		body := code[m[4]:m[5]]
		bodies = append(bodies, body)
		parts = append(parts, scriptPart{joined: line, widget: strings.Count(code[:m[4]], "\n")})
		line += strings.Count(body, "\n") + 2 // the frame puts a line with ";" between two
	}
	return strings.Join(bodies, "\n;\n"), parts
}

// scriptFault is where a script cannot be parsed.
type scriptFault struct {
	// says is the parser's own sentence.
	says string
	// line is the widget's, from 1; 0 for a script that parses.
	line int
	// opens says that the parser stopped at the first word of the line: what is wrong is then often the end of the line before.
	opens bool
}

// syntaxError is the first place where the script cannot be parsed.
func syntaxError(code, live string) scriptFault {
	script, parts := joinScripts(code, live)
	if len(parts) == 0 {
		return scriptFault{}
	}
	fault, found := parseFault(script)
	if !found {
		return scriptFault{}
	}
	at := 0
	var opens bool
	if l := fault.Location; l != nil {
		at, opens = l.Line-1, strings.TrimSpace(l.LineText[:min(l.Column, len(l.LineText))]) == ""
	}
	i, exact := slices.BinarySearchFunc(parts, at, func(p scriptPart, at int) int { return cmp.Compare(p.joined, at) })
	if !exact {
		i = max(0, i-1)
	}
	return scriptFault{says: fault.Text, line: parts[i].widget + at - parts[i].joined + 1, opens: opens}
}

// strayReturn is what the parser says of a return outside a function, and only of a module's: in other text it takes the return for a CommonJS file's.
const strayReturn = "Top-level return cannot be used inside an ECMAScript module"

// parseFault is the parser's first error. The format makes an await outside a function an error, as it is in the frame. A module is held to more than the
// frame asks, so of the second look only the stray return counts.
func parseFault(script string) (api.Message, bool) {
	options := api.TransformOptions{Loader: api.LoaderJS, Format: api.FormatIIFE, LogLevel: api.LogLevelSilent}
	if errs := api.Transform(script, options).Errors; len(errs) > 0 {
		return errs[0], true
	}
	errs := api.Transform(script+"\nexport {}", options).Errors
	if i := slices.IndexFunc(errs, func(m api.Message) bool { return m.Text == strayReturn }); i >= 0 {
		return errs[i], true
	}
	return api.Message{}, false
}

// doubt is the fault in words for the owner, and with the parser's sentence and the code for the builder.
func (f scriptFault) doubt(code string) (words, quoted string) {
	place := lineAt(code, f.line)
	if f.opens && f.line > 1 {
		place = lineAt(code, f.line-1) + " ⏎ " + place
	}
	return fmt.Sprintf("%s (line %d)", cannotParse, f.line), fmt.Sprintf("%s (line %d: %s; the parser says: %s)", cannotParse, f.line, place, f.says)
}
