package widgetsource

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// A name the library does not have fails late, or not at all: stage.size made the width of a tsunami no number, and its wave a ripple (2026-12-27). So the
// names used on the things of the library are held to those they have (ADR-0204). Only what is sure is told of: a name the page gives itself, asks for before it
// uses it, or that may stand for something else is left alone.

// libraryJSON names what each thing of the frame's library has, by what makes it. A test in the frontend (e2e/lab-names) holds it to the library, both ways.
//
//go:embed library.json
var libraryJSON []byte

var libraryNames = func() map[string][]string {
	names := map[string][]string{}
	if err := json.Unmarshal(libraryJSON, &names); err != nil {
		panic("widgetsource: library.json: " + err.Error())
	}
	return names
}()

const (
	noSuchName = "it uses a name that the library does not have"
	penOf      = "pen"
)

var (
	// makesThing is a variable that gets a stage, a plot or an effect.
	makesThing = regexp.MustCompile(`\b(?:const|let|var)\s+([A-Za-z_$][\w$]*)\s*=\s*(stage3d|stage2d|plot2d|fx\s*\.\s*[a-z]\w*)\s*\(`)
	// drawsWith is the function a flat stage draws with, and what it calls its pen.
	drawsWith = regexp.MustCompile(`\b([A-Za-z_$][\w$]*)\s*\.\s*draw\s*\(\s*(?:function\s*\w*\s*)?\(?\s*([A-Za-z_$][\w$]*)\s*\)?\s*(?:=>|\{)`)
	property  = regexp.MustCompile(`([A-Za-z_$][\w$]*)\s*\.\s*([A-Za-z_$][\w$]*)`)
)

// thing is a name of the page that stands for a part of the library.
type thing struct{ name, kind string }

// libraryThings are the things of the library in a script, by the names that stand for nothing else in it.
func libraryThings(live string) []thing {
	var things []thing
	for _, kind := range []string{"fx", "inputs"} {
		if bindings(live, kind) == 0 {
			things = append(things, thing{kind, kind})
		}
	}
	flat := map[string]bool{}
	for _, m := range makesThing.FindAllStringSubmatch(live, -1) {
		kind := strings.Join(strings.Fields(m[2]), "")
		if libraryNames[kind] == nil || bindings(live, m[1]) != 1 {
			continue
		}
		flat[m[1]] = kind == "stage2d"
		things = append(things, thing{m[1], kind})
	}
	for _, m := range drawsWith.FindAllStringSubmatch(live, -1) {
		if flat[m[1]] && bindings(live, m[2]) == 1 {
			things = append(things, thing{m[2], penOf})
		}
	}
	return things
}

// bindings counts the places where a name is declared, set or taken as a parameter: more than one, and it may be something else where it is used.
func bindings(live, name string) int {
	n := regexp.QuoteMeta(name)
	declared := regexp.MustCompile(`\b(?:const|let|var|function|class)\s+` + n + `(?:[^\w$]|$)|(?:const|let|var)\s*[\[{][^=;]*[^\w$.]` + n + `[^\w$][^=;]*[\]}]\s*=|,\s*` + n + `\s*=[^=>]`)
	param := regexp.MustCompile(`\(\s*(?:[^()]*[,{\[\s])?` + n + `\s*(?:[,}\]=][^()]*)?\)\s*(?:=>|\{)|(?:^|[^\w$.])` + n + `\s*=>`)
	set := regexp.MustCompile(`(?m)(?:^|[;{}(])\s*` + n + `\s*=[^=>]`)
	return len(declared.FindAllString(live, -1)) + len(param.FindAllString(live, -1)) + len(set.FindAllString(live, -1))
}

// isOwn says that the page gives this property itself, or looks whether it is there.
func isOwn(live, name, prop string) bool {
	n := `(?:^|[^\w$.])` + regexp.QuoteMeta(name) + `\s*\.\s*` + regexp.QuoteMeta(prop)
	return regexp.MustCompile(n+`\s*(?:=[^=]|\?|&&|\|\||[-+*/]=|\+\+|--)`).MatchString(live) ||
		regexp.MustCompile(`(?:typeof\s+|\bif\s*\(\s*!?\s*|!\s*)`+regexp.QuoteMeta(name)+`\s*\.\s*`+regexp.QuoteMeta(prop)+`\s*(?:\)|[!=]==?\s*['"u])`).MatchString(live)
}

// unknownNames are the doubts about names that the things of the library do not have, each told once.
func unknownNames(code string) (words, quoted []string) {
	live := blankTexts(code)
	things := libraryThings(live)
	told := map[string]bool{}
	for _, m := range property.FindAllStringSubmatchIndex(live, -1) {
		name, prop := live[m[2]:m[3]], live[m[4]:m[5]]
		i := slices.IndexFunc(things, func(t thing) bool { return t.name == name })
		if i < 0 || told[name+"."+prop] || len(told) == maxFaults || startsDeeper(live, m[2]) {
			continue
		}
		has := libraryNames[things[i].kind]
		if slices.Contains(has, prop) || isOwn(live, name, prop) {
			continue
		}
		told[name+"."+prop] = true
		line := 1 + strings.Count(code[:m[4]], "\n")
		words = append(words, fmt.Sprintf("%s (line %d)", noSuchName, line))
		quoted = append(quoted, fmt.Sprintf("%s: %s.%s (line %d: %s); it has: %s", noSuchName, name, prop, line, lineAround(code, m[5]), strings.Join(has, ", ")))
	}
	return words, quoted
}

// startsDeeper says that what stands here is itself a property (a.stage.size), or the end of another word.
func startsDeeper(live string, at int) bool {
	before := strings.TrimRight(live[:at], " \t")
	return strings.HasSuffix(before, ".") && !strings.HasSuffix(before, "...")
}
