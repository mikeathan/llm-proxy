package widgetsource

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/evanw/esbuild/pkg/api"

	"llm-proxy/internal/core/widgetsource/names"
)

// A script with one slip that no parser accepts runs not at all, and a check that looks for known words does not see it (conv_20261225073336: `{ dragRx = 0 }`,
// twice "ready"). So the script is parsed here, as the frame would run it, and never run.

const (
	cannotParse = "its script has a syntax error, so none of it runs"
	// alwaysThrows and neverRight are of code that parses, so the rest of the script does run.
	alwaysThrows = "its script has a line that fails whenever it runs"
	neverRight   = "its script has a line that never does what it says"
	isUndeclared = "its script uses a name that is declared nowhere, so it stops there"
)

// maxFaults is the most faults told of one script: there is one repair, so it is told more than the first, and a small window has no room for hundreds.
const maxFaults = 5

// sureFaults are the parser's warnings that hold whatever the widget is meant to do. Its others are about style, or code that may be meant (a key written
// twice): a doubt costs another reply of the model, so they are left out.
var sureFaults = map[string]string{
	"assign-to-constant":      alwaysThrows,
	"class-name-will-throw":   alwaysThrows,
	"private-name-will-throw": alwaysThrows,
	"delete-super-property":   alwaysThrows,
	"equals-nan":              neverRight,
	"equals-new-object":       neverRight,
	"impossible-typeof":       neverRight,
	"semicolon-after-return":  neverRight,
	"suspicious-boolean-not":  neverRight,
}

var (
	// scriptBody is a script and what is in it; one that is not closed goes on to the end, as in a browser.
	scriptBody = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)(?:</script|\z)`)
	identifier = regexp.MustCompile(`[A-Za-z_$][\w$]*`)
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

// scriptFault is a place where a script cannot work.
type scriptFault struct {
	// problem is the core's own sentence, says the parser's.
	problem, says string
	// line is the widget's, from 1.
	line int
	// cause is the line the parser's note points at, where a fault may have to be mended (the const and not what sets it); 0 for none.
	cause int
	// opens says that the parser stopped at the first word of the line: what is wrong is then often the end of the line before.
	opens bool
}

// scriptFaults is what the parser is sure cannot work: the first place where the script cannot be parsed or, in one that can be, the lines that fail
// whenever they run or never do what they say.
func scriptFaults(code, live string) []scriptFault {
	script, parts := joinScripts(code, live)
	if len(parts) == 0 {
		return nil
	}
	broken, warnings := parse(script)
	if broken != nil {
		f := faultAt(*broken, cannotParse, parts)
		f.opens = broken.Location != nil && strings.TrimSpace(broken.Location.LineText[:min(broken.Location.Column, len(broken.Location.LineText))]) == ""
		return []scriptFault{f}
	}
	var faults []scriptFault
	for _, w := range warnings {
		if problem := sureFaults[w.ID]; problem != "" && len(faults) < maxFaults {
			faults = append(faults, faultAt(w, problem, parts))
		}
	}
	return append(faults, earlyFaults(code, live, parts)...)
}

// earlyFaults are the uses of a const, let or class before its line (early.go), read from the scripts without their comments and texts.
func earlyFaults(code, live string, parts []scriptPart) []scriptFault {
	bare, _ := joinScripts(blankTexts(code), live)
	var faults []scriptFault
	for _, e := range earlyUses(bare) {
		faults = append(faults, scriptFault{problem: alwaysThrows, says: "\"" + e.name + "\" is used before the line that declares it", line: lineOf(bare, e.use, parts), cause: lineOf(bare, e.line, parts)})
	}
	return faults
}

// undeclaredFaults are the names that nothing gives the script (names/undeclared.go), each at the first place that reads it.
func undeclaredFaults(code, live string) []scriptFault {
	script, parts := joinScripts(live, live)
	bare, _ := joinScripts(blankTexts(code), live)
	missing := names.Undeclared(live, script)
	var faults []scriptFault
	for _, name := range missing[:min(len(missing), maxFaults)] {
		// In a template it is a part of a text, and only there.
		at := firstUse(bare, name)
		if at < 0 {
			at = max(0, firstUse(script, name))
		}
		faults = append(faults, scriptFault{problem: isUndeclared, says: "\"" + name + "\" is not defined", line: lineOf(script, at, parts)})
	}
	return faults
}

// firstUse is where a script first reads a name, or else -1.
func firstUse(script, name string) int {
	for _, m := range identifier.FindAllStringIndex(script, -1) {
		if script[m[0]:m[1]] == name && isRead(script, m[0], m[1]) {
			return m[0]
		}
	}
	return -1
}

// faultAt is the parser's message at its line of the widget.
func faultAt(m api.Message, problem string, parts []scriptPart) scriptFault {
	f := scriptFault{problem: problem, says: m.Text, line: widgetLine(m.Location, parts)}
	if len(m.Notes) > 0 && m.Notes[0].Location != nil {
		f.cause = widgetLine(m.Notes[0].Location, parts)
	}
	return f
}

// lineOf is the line of the widget, from 1, for a byte of the joined scripts.
func lineOf(script string, at int, parts []scriptPart) int {
	return widgetLine(&api.Location{Line: 1 + strings.Count(script[:at], "\n")}, parts)
}

// widgetLine is the line of the widget, from 1, for a place in the joined scripts; one with no place is at their start.
func widgetLine(l *api.Location, parts []scriptPart) int {
	at := 0
	if l != nil {
		at = l.Line - 1
	}
	i, exact := slices.BinarySearchFunc(parts, at, func(p scriptPart, at int) int { return cmp.Compare(p.joined, at) })
	if !exact {
		i = max(0, i-1)
	}
	return parts[i].widget + at - parts[i].joined + 1
}

// strayReturn is what the parser says of a return outside a function, and only of a module's: in other text it takes the return for a CommonJS file's.
const strayReturn = "Top-level return cannot be used inside an ECMAScript module"

// parse is the parser's first error, nil for a script that parses, and else its warnings. The format makes an await outside a function an error, as it is in
// the frame. A module is held to more than the frame asks, so of the second look only the stray return counts.
func parse(script string) (*api.Message, []api.Message) {
	options := api.TransformOptions{Loader: api.LoaderJS, Format: api.FormatIIFE, LogLevel: api.LogLevelSilent}
	first := api.Transform(script, options)
	if len(first.Errors) > 0 {
		return &first.Errors[0], nil
	}
	errs := api.Transform(script+"\nexport {}", options).Errors
	if i := slices.IndexFunc(errs, func(m api.Message) bool { return m.Text == strayReturn }); i >= 0 {
		return &errs[i], nil
	}
	return nil, first.Warnings
}

// doubt is the fault in words for the owner, and with the parser's sentence and the code for the builder.
func (f scriptFault) doubt(code string) (words, quoted string) {
	place := lineAt(code, f.line)
	if f.opens && f.line > 1 {
		place = lineAt(code, f.line-1) + " ⏎ " + place
	}
	says := f.says
	if f.cause > 0 && f.cause != f.line {
		says += fmt.Sprintf(", which comes from line %d: %s", f.cause, lineAt(code, f.cause))
	}
	return fmt.Sprintf("%s (line %d)", f.problem, f.line), fmt.Sprintf("%s (line %d: %s; the parser says: %s)", f.problem, f.line, place, says)
}
