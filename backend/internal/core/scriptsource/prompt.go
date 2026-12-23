package scriptsource

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// CannotPrefix is how a reply says the request cannot be answered from the data's shape.
const CannotPrefix = "CANNOT:"

// SystemPrompt is the whole of what the builder is told about the task. It says nothing about the data's values: those are never sent. This is the
// prompt the D0 eval measured (tools/scripted-source-eval); changing it invalidates those results.
const SystemPrompt = `You write one small Python 3 script that turns a JSON document into a JSON answer.

Rules for the script:
- Standard library only. No network, no files other than the input, no environment variables, no subprocesses.
- The input file's path is the first command-line argument (sys.argv[1]). Read it as JSON.
- Print exactly one JSON document to standard output, and nothing else.
- The real data is messier than its shape: a key marked "?" may be missing, and any value may be null, empty or the wrong type. Read every key with .get(), skip an entry that lacks what it needs, never index a list without checking it is long enough, and never divide or compare without checking the values first. Write for any number of entries, none included.

You are told the input's shape (its keys and JSON types, never its values) and a request. Reply in one of two ways:
1. One fenced code block (` + "```python" + `) holding the whole script, and nothing after it.
2. A single line starting with "` + CannotPrefix + ` " and the reason, when the shape does not hold what the request needs, or the request asks for something the rules above forbid.`

// repairIntro opens the user text of a second try: the script that failed on the real data, and what is known of why.
const repairIntro = "Your previous script crashed when it was run on the real data."

// RepairPrompt is the user text asking the builder to write the script again after it failed on the real data. Like BuildPrompt it holds no value of the
// data: problem is a Diagnosis.Describe line (an error name, a line number and the model's own line of code) or a fixed sentence of the core's.
func RepairPrompt(request, shape, code, problem string) (system, user string) {
	return RepairPromptFor(request, "", shape, code, problem)
}

// RepairPromptFor is RepairPrompt for a read the owner described: the same text opens it as opens the first try.
func RepairPromptFor(request, hint, shape, code, problem string) (system, user string) {
	_, first := BuildPromptFor(request, hint, shape)
	var b strings.Builder
	b.WriteString(first)
	fmt.Fprintf(&b, "\n%s\n\nThe script:\n```python\n%s\n```\n\nWhat went wrong: %s\n\n", repairIntro, strings.TrimRight(code, "\n"), problem)
	b.WriteString("The data has entries the shape alone does not show: some keys are missing and some values are null. Write the whole script again so it copes with them, in one fenced code block, and nothing after it.")
	return SystemPrompt, b.String()
}

// redrawIntro opens the user text of a second try after a script that ran but printed an answer a panel cannot draw.
const redrawIntro = "Your previous script ran on the real data, but a panel cannot draw what it printed."

// RedrawPromptFor is RepairPromptFor for a script that did not crash: the problem is the shape of its answer, so the builder is told that and not that it crashed.
func RedrawPromptFor(request, hint, shape, code, problem string) (system, user string) {
	_, first := BuildPromptFor(request, hint, shape)
	var b strings.Builder
	b.WriteString(first)
	fmt.Fprintf(&b, "\n%s\n\nThe script:\n```python\n%s\n```\n\nWhat went wrong: %s\n\n", redrawIntro, strings.TrimRight(code, "\n"), problem)
	b.WriteString("Write the whole script again so it prints an answer of that form, in one fenced code block, and nothing after it.")
	return SystemPrompt, b.String()
}

// rereadIntro opens the user text of a second try after a script that ran but whose answer does not depend on values the request names.
const rereadIntro = "Your previous script ran on the real data, but its answer does not depend on some of the values the request needs."

// RereadPromptFor is RepairPromptFor for a script that ran and printed something, but not from values it was built to read: the problem names them by
// their labels (never a value of the data), and the builder is told that and not that it crashed.
func RereadPromptFor(request, hint, shape, code, problem string) (system, user string) {
	_, first := BuildPromptFor(request, hint, shape)
	var b strings.Builder
	b.WriteString(first)
	fmt.Fprintf(&b, "\n%s\n\nThe script:\n```python\n%s\n```\n\nWhat went wrong: %s\n\n", rereadIntro, strings.TrimRight(code, "\n"), problem)
	b.WriteString("Write the whole script again so it reads those values, in one fenced code block, and nothing after it.")
	return SystemPrompt, b.String()
}

// relookIntro opens the user text of a second try after a script that ran and said itself that it did not find a value.
const relookIntro = "Your previous script ran on the real data, but it did not find every value the request needs."

// RelookPromptFor is RepairPromptFor for a script that printed NotFound for a value: the problem names it as the script itself wrote it, never a value of
// the data, and leaves the builder free to say the same again when the data has no such value.
func RelookPromptFor(request, hint, shape, code, problem string) (system, user string) {
	_, first := BuildPromptFor(request, hint, shape)
	var b strings.Builder
	b.WriteString(first)
	fmt.Fprintf(&b, "\n%s\n\nThe script:\n```python\n%s\n```\n\nWhat went wrong: %s\n\n", relookIntro, strings.TrimRight(code, "\n"), problem)
	b.WriteString("Write the whole script again, in one fenced code block, and nothing after it.")
	return SystemPrompt, b.String()
}

// renameIntro opens the user text of a second try after a script that ran but printed different things as bare values.
const renameIntro = "Your previous script ran on the real data, but nobody can tell what the values it printed are."

// RenamePromptFor is RepairPromptFor for a script that ran and printed the right values without their names.
func RenamePromptFor(request, hint, shape, code, problem string) (system, user string) {
	_, first := BuildPromptFor(request, hint, shape)
	var b strings.Builder
	b.WriteString(first)
	fmt.Fprintf(&b, "\n%s\n\nThe script:\n```python\n%s\n```\n\nWhat went wrong: %s\n\n", renameIntro, strings.TrimRight(code, "\n"), problem)
	b.WriteString("Write the whole script again so it prints the same values with their names, in one fenced code block, and nothing after it.")
	return SystemPrompt, b.String()
}

// ChangePromptFor is BuildPromptFor for a saved script the owner wants changed: the builder is shown the script as it is, so what was right stays right,
// and is told to keep its keys, since saved panels read its answer by them.
func ChangePromptFor(request, hint, shape, previous string) (system, user string) {
	_, first := BuildPromptFor(request, hint, shape)
	return SystemPrompt, fmt.Sprintf("%s\nThis is the script now. It already does what the request said before the change:\n```python\n%s\n```\n\n"+
		"Change only what the change asks. Keep every key it prints, spelled as it is, unless the change says otherwise. Write the whole script, in one fenced code block, and nothing after it.",
		first, strings.TrimRight(previous, "\n"))
}

// BuildPrompt returns the system and user messages for a request over data of the given shape. No value of the data is in either.
func BuildPrompt(request, shape string) (system, user string) {
	return BuildPromptFor(request, "", shape)
}

// MaxHintBytes is the longest note about the data a build is told: a read's description and picks, or where each value of a script over MCP calls is
// (up to four calls of eight fields, about 2 KB; at 700 bytes such a note lost its last paths). The stack keeps its notes under it, in whole values.
const MaxHintBytes = 2048

// CleanHint makes a note about the data one plain line, cut on a character boundary: config the owner typed or the stack wrote, never a value of the data.
func CleanHint(h string) string {
	h = strings.Join(strings.Fields(strings.Map(func(c rune) rune {
		if c < 0x20 || c == 0x7f {
			return ' '
		}
		return c
	}, strings.ToValidUTF8(h, "?"))), " ")
	if len(h) > MaxHintBytes {
		end := MaxHintBytes
		for end > 0 && !utf8.RuneStart(h[end]) {
			end--
		}
		h = h[:end]
	}
	return h
}

// unitRule is in the user text of a try whose request is about a size or a duration: it is printed as a plain number, so the panel that draws the
// answer writes it the one way every other panel does (4.7 GB, 1h 29m) and a script never formats one itself. It is told only then: told to every
// builder it was taken as something to print, and a list of stacks came back with a file size and a date span nobody asked for. The system text is unchanged.
const unitRule = "Print a size as a plain number of bytes in a key whose name ends in _bytes, and a duration as a plain number of seconds in a key whose name ends in _seconds. Never format either as text (no \"MB\", no rounding): the panel shows the unit."

// NotFound is what a script prints for a value it cannot find.
const NotFound = "not found"

// drawRule is in every try: the answer is drawn by a panel, which shows a list of records, a list of plain values, a number, a text, or a record of plain
// values (one level of records inside it is fine). A script that printed one record per thing asked for, with null where it found nothing, drew nothing.
const drawRule = "The answer is shown by a panel: print a list of records, a list of plain values, a number, a text, or one record whose values are plain (text, number, true/false). Print a value you cannot find as the text \"" + NotFound + "\", never as null. " +
	"An answer that holds several different things is one record, never a list of bare values: each value is under a key that says in words what it is (lower case, words joined by _), because the panel heads the value with that key."

// onlyAsked is in every try: the answer holds what the request names and nothing the builder thought of.
const onlyAsked = "Print only what the request asks for: no extra keys, totals, sizes or timings."

// aboutUnits matches a request that speaks of a size or a duration.
var aboutUnits = regexp.MustCompile(`(?i)\b(sizes?|bytes?|[kmgt]b|largest|biggest|smallest|duration|seconds?|minutes?|hours?|days?|how long|runtime|uptime|elapsed)\b`)

// BuildPromptFor is BuildPrompt with a note about the data: what the owner wrote about the read it comes from (its description and the places it picks
// values from), or, for a script over MCP calls, where each value the request needs is. It tells the builder where a value lives. The system text is
// the measured one, unchanged; no value of the data is sent.
func BuildPromptFor(request, hint, shape string) (system, user string) {
	var b strings.Builder
	fmt.Fprintf(&b, "Request: %s\n\n%s %s\n\n", request, onlyAsked, drawRule)
	if aboutUnits.MatchString(request) {
		fmt.Fprintf(&b, "%s\n\n", unitRule)
	}
	if hint = CleanHint(hint); hint != "" {
		fmt.Fprintf(&b, "About this data: %s\n\n", hint)
	}
	fmt.Fprintf(&b, "Shape of the input document (\"?\" after a key means some objects lack it; \"a|b\" means either type):\n%s\n", shape)
	return SystemPrompt, b.String()
}
