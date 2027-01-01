// Package names finds the names that a script of the Lab reads and nothing gives it.
package names

import (
	_ "embed"
	"regexp"
	"slices"
	"strings"

	"github.com/evanw/esbuild/pkg/api"
)

// A name that is declared nowhere stops the script at the line that reads it: the owner's saved volcano island fails with "matMatBarrel is not defined" (2027-01-01).
// To the parser it is a name from outside, which may be there. So the names that the frame has are known here (ADR-0226), and the parser says which of the others stand for
// nothing in the script. Whatever may still give a name is taken for one that does, since a doubt costs another reply of the model.

// globalsText names what the frame has of its own: the browser's, and the library's. A test in the frontend (e2e/lab-names) holds it to the frame.
//
//go:embed globals.txt
var globalsText string

// reserved are the words that are no names, and "arguments", which every function has.
const reserved = `arguments await break case catch class const continue debugger default delete do else enum export extends false finally for function if implements import in instanceof
interface let new null package private protected public return static super switch this throw true try typeof var void while with yield`

var knownNames = func() map[string]bool {
	known := map[string]bool{}
	for _, name := range strings.Fields(globalsText + " " + reserved) {
		known[name] = true
	}
	return known
}()

// unbound marks a name in the parser's output that nothing in the script declares.
const unbound = "__unbound_"

var (
	word       = regexp.MustCompile(`[A-Za-z_$][\w$]*`)
	marked     = regexp.MustCompile(`(typeof\s+)?` + unbound + `([\w$]+)`)
	givesNames = regexp.MustCompile(`\bwith\s*\(|\beval\s*\(|\b(?:assign|definePropert(?:y|ies))\s*\(\s*(?:window|globalThis|self)\b`)
	// onWindow and asID are a name that the script puts on the window, and one that an element has: the window gives each element by its id.
	onWindow = regexp.MustCompile(`\b(?:window|globalThis|self|this)\s*(?:\?\.|\.|(?:\?\.)?\[\s*["'` + "`" + `])\s*([A-Za-z_$][\w$]*)`)
	asID     = regexp.MustCompile(`(?i)\b(?:id|name)\b["']?\s*[=:,]\s*\\?["'` + "`" + `]?([A-Za-z_$][\w$]*)`)
)

// Undeclared are the names that a script reads and nothing gives it, in the order the parser meets them. live is the widget without its comments, script the part that runs.
func Undeclared(live, script string) []string {
	if givesNames.MatchString(script) {
		return nil
	}
	found, asked := unboundIn(script, givenBy(live))
	set := setIn(script, found)
	return slices.DeleteFunc(found, func(name string) bool { return asked[name] || set[name] })
}

// givenBy are the names that a widget gives in another way than by declaring them.
func givenBy(live string) map[string]bool {
	given := map[string]bool{}
	for _, pattern := range []*regexp.Regexp{onWindow, asID} {
		for _, m := range pattern.FindAllStringSubmatch(live, -1) {
			given[m[1]] = true
		}
	}
	return given
}

// unboundIn are the names that stand for nothing the script declares or is given, and those of them that it asks for with typeof.
func unboundIn(script string, given map[string]bool) (found []string, asked map[string]bool) {
	marks := map[string]string{}
	for _, name := range word.FindAllString(script, -1) {
		if !knownNames[name] && !given[name] {
			marks[name] = unbound + name
		}
	}
	asked = map[string]bool{}
	for _, m := range marked.FindAllStringSubmatch(string(replaced(script, marks).Code), -1) {
		asked[m[2]] = asked[m[2]] || m[1] != ""
		if !slices.Contains(found, m[2]) {
			found = append(found, m[2])
		}
	}
	return found, asked
}

// setIn are those of the names that the script sets: without being declared, a name is made by that. With a number in its place the parser warns of each place that sets it.
func setIn(script string, names []string) map[string]bool {
	numbers := map[string]string{}
	for _, name := range names {
		numbers[name] = "0"
	}
	set := map[string]bool{}
	for _, w := range replaced(script, numbers).Warnings {
		if w.ID == "assign-to-define" && w.Location != nil {
			set[word.FindString(w.Location.LineText[min(w.Location.Column, len(w.Location.LineText)):])] = true
		}
	}
	return set
}

// replaced is the script with something else in the place of these names, wherever they stand for nothing that it declares.
func replaced(script string, names map[string]string) api.TransformResult {
	return api.Transform(script, api.TransformOptions{Loader: api.LoaderJS, Format: api.FormatIIFE, LogLevel: api.LogLevelSilent, TreeShaking: api.TreeShakingFalse, Define: names})
}
