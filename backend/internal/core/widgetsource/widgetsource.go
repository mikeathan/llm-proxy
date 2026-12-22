// Package widgetsource is what a widget is written from and held to before the owner sees it (ADR-0159): the prompt of the isolated builder and a static
// check of its reply. The check is about whether the widget will work, never about whether it is safe: what keeps a widget from the owner's data is the
// frame it runs in (transport/http/widgetframe), which trusts none of this.
package widgetsource

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// MaxCodeBytes is the longest widget kept: its markup, styles and script together. The SDK's stacksdk.MaxWidgetCodeBytes holds the same number.
const MaxCodeBytes = 48 << 10

// SystemPrompt is the whole of what the builder is told about the task. The classes and colours it names are the ones the frame's own stylesheet
// (transport/http/widgetframe/shell.css) defines; a test holds the two together.
const SystemPrompt = `You write one small self-contained widget for a dashboard card, as a piece of HTML with its own <style> and <script>.

Where it runs:
- In an isolated frame with no network at all. Nothing can be loaded: no CDN, library, web font, remote image, map tile, fetch, WebSocket or import. Write everything yourself in plain HTML, CSS and JavaScript.
- Nothing can be kept or opened: no localStorage, sessionStorage, cookies or IndexedDB, no alert, confirm or prompt, no links, new windows, downloads or iframes.
- document.write and native dragging (the draggable attribute) do nothing: build elements, and drag with pointer events.
- Inline handlers do not run: never write onclick="..." or any on...="..." attribute. Use addEventListener.
- Pictures are inline SVG, a canvas (2D or WebGL) or a data: address. For 3D write WebGL yourself, or project points onto a 2D canvas.

How it looks:
- The card is 280 to 900 pixels wide and grows with the content up to 800 pixels tall. Fit any width; do not use 100vh or position: fixed, and give a canvas a height in pixels. Do not draw a title: the card has one.
- The page already styles buttons, inputs, selects, tables and headings in the dashboard's theme. Use its colours, never your own background for the whole page: var(--bg) var(--panel) var(--text) var(--muted) var(--line) var(--accent) var(--on-accent) var(--good) var(--bad).
- Ready classes: row (a line that wraps), grid (equal columns that fit the width), card (a box), big (a large figure), muted (quiet text), primary (the main button).

How it works:
- Finish it: every control does something, bad input is handled and said beside the control, and it works by keyboard and touch. Give each input a label. For a loop that draws use requestAnimationFrame, and never write a loop that can run forever.
- Put values into the page with textContent. Never use eval.

Reply in one of two ways:
1. One fenced code block (` + "```html" + `) holding the whole widget, and nothing after it.
2. A single line starting with "CANNOT: " and the reason, when the request needs the internet, live or saved data that is not listed as a reading, or something else the rules above forbid.`

// MaxReadings is how many readings a widget may be given. The SDK's stacksdk.MaxWidgetReadings holds the same number.
const MaxReadings = 8

const (
	maxNameRunes = 60
	maxColumns   = 8
)

// Reading is a value the widget will be given, as the builder is told of it: its name, its kind (a panel piece's), its unit and a table's headings.
type Reading struct {
	Name    string
	Kind    string
	Unit    string
	Columns []string
}

// Ask is one widget to write: the request, the code of the widget being changed (empty for a new one) and the readings it will be given.
type Ask struct {
	Request  string
	Previous string
	Readings []Reading
}

// shapes is what the page hands a widget for each kind of reading; the page builds them in frontend/src/domain/widgets.ts, and a test there and one here
// name the same fields.
var shapes = map[string]string{
	"number": `{ text, number, unit }: text is ready to show with its unit, number is for drawing and may be null`,
	"status": `{ text, ok }: ok is true when all is well`,
	"text":   `{ text }`,
	"list":   `{ items: [{ label, value }] }: both are text`,
	"table":  `{ columns: [text], rows: [[text]], numbers: [[number or null]] or null }: numbers has the rows' cells as numbers`,
	"chart":  `{ points: [{ x, y }] }: in the order the service sent them; x is a number or text, y a number`,
	"image":  `{ image }: a data: address for an img`,
}

// memoryHelp is told to the builder of a widget with no readings (ADR-0161); the frame's shell defines widgetMemory (widgetframe/shell.js), and a test holds
// the two together.
const memoryHelp = `
State lives in variables and is gone on a reload. When the widget has something worth keeping between visits (a list, a score, a setting, when a timer ends), use widgetMemory, and nothing else:
- widgetMemory.value is the last object saved, or null: the first time, and always while the owner tries the widget before adding it. Read it once at the start and check its fields; an older version may have saved it.
- widgetMemory.save(object) keeps an object of at most 4000 characters as JSON in place of the last. Call it when something changes, never on a timer or in a loop. For a running timer save the time it ends, not the seconds left.
`

// stateless is told to the builder of a widget that has readings: it may keep nothing.
const stateless = "\nState lives in variables and is gone on a reload; nothing can be kept.\n"

const readingsHelp = `How the widget gets them: window receives a "readings" event once the script has run and again at each refresh, and e.detail is an object with one entry for each name above.

window.addEventListener('readings', (e) => { const r = e.detail["<name>"]; /* draw it */ })

- Any entry may instead be { missing: true }, when the service did not answer or this browser is not given readings: say "no reading" there and keep working. An entry with old: true is the last good one.
- Add the listener while the script runs, not later. Until the first event show a quiet placeholder. Draw from scratch or update in place at each event; never add a second copy.
- These are the only values there are. The widget cannot ask for more, change anything or send anything. Never make up sample values.
`

func clean(s string) string {
	s = strings.Join(strings.Fields(strings.ReplaceAll(s, `"`, "'")), " ")
	if r := []rune(s); len(r) > maxNameRunes {
		s = string(r[:maxNameRunes])
	}
	return s
}

// readingsText tells the builder what the widget will be given, with the shapes of the kinds it has, or, for one that is given nothing, what it may keep. A name is quoted as it will be sent
// (JSON), since the script looks it up by that text.
func readingsText(list []Reading) string {
	if len(list) == 0 {
		return memoryHelp
	}
	var b strings.Builder
	b.WriteString(stateless)
	b.WriteString("\nThe widget is given these readings of the owner's (names and shapes only; their values are not shown to you):\n")
	seen := map[string]bool{}
	var kinds []string
	for _, r := range list {
		name, err := json.Marshal(r.Name)
		if err != nil {
			continue
		}
		fmt.Fprintf(&b, "- %s: %s", name, clean(r.Kind))
		if r.Unit != "" {
			fmt.Fprintf(&b, ", the service's unit is %s", clean(r.Unit))
		}
		if len(r.Columns) > 0 {
			cols := make([]string, 0, len(r.Columns))
			for _, c := range r.Columns[:min(len(r.Columns), maxColumns)] {
				cols = append(cols, clean(c))
			}
			fmt.Fprintf(&b, ", columns %s", strings.Join(cols, " | "))
		}
		b.WriteString("\n")
		if !seen[r.Kind] {
			seen[r.Kind] = true
			kinds = append(kinds, r.Kind)
		}
	}
	b.WriteString("\nEach kind's entry:\n")
	for _, k := range kinds {
		if shapes[k] != "" {
			fmt.Fprintf(&b, "- %s: %s\n", k, shapes[k])
		}
	}
	b.WriteString("\n" + readingsHelp)
	return b.String()
}

// Prompt returns the system and user texts for a widget.
func (a Ask) Prompt() (system, user string) {
	var b strings.Builder
	if a.Previous == "" {
		fmt.Fprintf(&b, "The widget: %s\n", a.Request)
	} else {
		fmt.Fprintf(&b, "This is the widget now:\n```html\n%s\n```\n\nChange it: %s\n\nKeep everything the change does not touch, and reply with the whole widget.\n", strings.TrimRight(a.Previous, "\n"), a.Request)
	}
	b.WriteString(readingsText(a.Readings))
	return SystemPrompt, b.String()
}

// Repair asks for the widget again after a check found a problem with it. The code a change started from is left out: the last reply holds the whole widget
// with the change in it, and the three together would not fit a small window.
func (a Ask) Repair(code, problem string) (system, user string) {
	first := fmt.Sprintf("The widget: %s\n", a.Request)
	if a.Previous != "" {
		first = fmt.Sprintf("You were asked to change a widget: %s\n", a.Request)
	}
	first += readingsText(a.Readings)
	return SystemPrompt, fmt.Sprintf("%s\nYour last reply will not work: %s.\n\nYour last reply:\n```html\n%s\n```\n\nWrite the whole widget again without that, in one fenced code block marked html, and nothing after it.",
		first, problem, strings.TrimRight(code, "\n"))
}

// ignoresReadings is the problem of a widget that was given readings and never looks at them.
const ignoresReadings = `it never uses its readings: listen for the "readings" event on window`

// Problem says why this widget would not work as written, for the builder's second try, or "" when nothing was found.
func (a Ask) Problem(code string) string {
	found := Problem(code)
	if len(a.Readings) == 0 || strings.Contains(code, "readings") {
		return found
	}
	if found == "" {
		return ignoresReadings
	}
	return found + "; and " + ignoresReadings
}

type rule struct {
	pattern *regexp.Regexp
	problem string
}

// rules are the things that cannot work in the frame and that a model writes anyway. They are read as text, so a string in the script can trip one; that
// costs a second ask and never a refusal.
var rules = []rule{
	{regexp.MustCompile(`(?i)<[a-z][^<>]*\son[a-z]+\s*=\s*["']`), "it uses an inline on...= handler, which does not run: use addEventListener"},
	{regexp.MustCompile(`(?i)(?:\b(?:src|href|action|poster)\s*=\s*["']?\s*|url\(\s*["']?\s*)(?:https?:)?//`), "it loads or links to an address on the internet, and there is no network"},
	{regexp.MustCompile(`(?i)@import\b|\bimport\s*\(|\bimport\s+[\w{*][^;\n]*\bfrom\b|<script[^>]*\ssrc\s*=`), "it imports a file, and nothing can be loaded"},
	{regexp.MustCompile(`\bfetch\s*\(|\bnew\s+(?:XMLHttpRequest|WebSocket|EventSource|SharedWorker|Worker)\b|\bsendBeacon\b`), "it makes a network request or starts a worker, and neither is possible"},
	{regexp.MustCompile(`\b(?:localStorage|sessionStorage|indexedDB)\b|\bdocument\.cookie\b`), "it uses browser storage, which fails here: keep state in variables, or in widgetMemory if you were told of it"},
	{regexp.MustCompile(`\bdocument\s*\.\s*(?:open|write|writeln)\s*\(`), "it uses document.write, which does not work here: build elements instead"},
	{regexp.MustCompile(`(?i)<(?:iframe|frame|object|embed)\b`), "it embeds another page, which is blocked"},
}

// Problem says why a widget would not work as written, for the builder's second try, or "" when nothing was found.
func Problem(code string) string {
	var found []string
	for _, r := range rules {
		if r.pattern.MatchString(code) {
			found = append(found, r.problem)
		}
	}
	return strings.Join(found, "; and ")
}
