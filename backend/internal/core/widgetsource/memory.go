package widgetsource

import (
	"regexp"
	"strings"
)

// A widget's memory is null the first time, and always on the card it is tried on (ADR-0161), so a widget that reads a field of it unasked fails as it opens,
// before any of its buttons work (conv_20261223111946). It had asked: typeof null is "object".

// safeRead is the line the builder is told to read its memory with.
const safeRead = `const saved = widgetMemory.value || {}`

const readsEmptyMemory = "it reads a field of widgetMemory.value, which is null until something was saved (typeof null is 'object' too): start with " + safeRead

const memoryValue = `(?:window\s*\.\s*)?\bwidgetMemory\s*\??\.\s*value`

var (
	// namesMemory and namesValue find the names a widget gives its memory and what it holds; one given with something to fall back on is no such name.
	namesMemory = regexp.MustCompile(`([A-Za-z_$][\w$]*)\s*=\s*(?:window\s*\.\s*)?widgetMemory[ \t]*(?:[;,\n]|$)`)
	namesValue  = regexp.MustCompile(`([A-Za-z_$][\w$]*)\s*=\s*` + memoryValue + `[ \t]*(?:[;,\n]|$)`)
	catches     = regexp.MustCompile(`\bcatch\b`)
)

// emptyMemory is where the code reads a field of what it kept without having asked whether there is any: the span of the first such place, nil for none. One
// question about it anywhere clears the widget, as does a catch: a doubt costs another reply of the model, minutes on a slow one.
func emptyMemory(live string) []int {
	if !strings.Contains(live, "widgetMemory") || catches.MatchString(live) {
		return nil
	}
	held := []string{memoryValue}
	for _, m := range namesMemory.FindAllStringSubmatch(live, -1) {
		held = append(held, regexp.QuoteMeta(m[1])+`\s*\??\.\s*value`)
	}
	for _, m := range namesValue.FindAllStringSubmatch(live, -1) {
		held = append(held, regexp.QuoteMeta(m[1]))
	}
	value := `(?:^|[^\w$.])(?:` + strings.Join(held, "|") + `)`
	// Neither of these tells null from an object, so they are no question; they are blanked with their length kept.
	idle := regexp.MustCompile(`\btypeof\s*\(?` + value + `\b\s*\)?\s*[!=]==?\s*["'\x60]\w+["'\x60]|` + value + `\s*[!=]==\s*undefined\b`)
	asked := idle.ReplaceAllStringFunc(live, func(s string) string { return strings.Repeat(" ", len(s)) })
	if regexp.MustCompile(`!\s*(?:` + strings.Join(held, "|") + `)\b|` + value + `\s*(?:\)|&&|\|\||\?|[!=]==?)`).MatchString(asked) {
		return nil
	}
	return regexp.MustCompile(value + `\s*(?:\.\s*[A-Za-z_$]|\[)`).FindStringIndex(live)
}
