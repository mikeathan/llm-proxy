// Package widgetsource is what a widget is written from and held to before the owner sees it (ADR-0159): the prompt of the isolated builder and a static
// check of its reply. The check is about whether the widget will work, never about whether it is safe: what keeps a widget from the owner's data is the
// frame it runs in (transport/http/widgetframe), which trusts none of this.
package widgetsource

import (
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
- Nothing can be kept or opened: no localStorage, sessionStorage, cookies or IndexedDB, no alert, confirm or prompt, no links, new windows, downloads or iframes. State lives in variables and is gone on a reload.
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
2. A single line starting with "CANNOT: " and the reason, when the request needs live or saved data, the internet or something else the rules above forbid.`

// BuildPrompt returns the system and user texts for a widget. previous is the code of the widget being changed, empty for a new one.
func BuildPrompt(request, previous string) (system, user string) {
	var b strings.Builder
	if previous == "" {
		fmt.Fprintf(&b, "The widget: %s\n", request)
		return SystemPrompt, b.String()
	}
	fmt.Fprintf(&b, "This is the widget now:\n```html\n%s\n```\n\nChange it: %s\n\nKeep everything the change does not touch, and reply with the whole widget.\n", strings.TrimRight(previous, "\n"), request)
	return SystemPrompt, b.String()
}

// RepairPrompt asks for the widget again after a check found a problem with it.
func RepairPrompt(request, previous, code, problem string) (system, user string) {
	_, first := BuildPrompt(request, previous)
	return SystemPrompt, fmt.Sprintf("%s\nYour last reply will not work: %s.\n\nYour last reply:\n```html\n%s\n```\n\nWrite the whole widget again without that, in one fenced code block marked html, and nothing after it.",
		first, problem, strings.TrimRight(code, "\n"))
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
	{regexp.MustCompile(`\b(?:localStorage|sessionStorage|indexedDB)\b|\bdocument\.cookie\b`), "it uses browser storage, which fails here: keep state in variables"},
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
