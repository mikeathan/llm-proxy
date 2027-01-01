package widgetsource

import (
	"regexp"
	"slices"
	"strings"
)

// A const, let or class used before its line stops the script there, and everything under it never runs: the owner's locomotive page made its water tower
// with a brass that came later, so it showed no engine and no light (2026-12-29). The parser says nothing of it, so the text is read here. Only what is sure
// to run before that line counts: the top of the script, its blocks, and a function called where it stands. In any doubt nothing is said.

var (
	declares = regexp.MustCompile(`(?m)(?:^|[;{}])\s*(?:const|let|class)\s+([A-Za-z_$][\w$]*)`)
	// Each of these is what stands right before the "{" it tells of.
	calledHere    = regexp.MustCompile(`(?:^|[;{}])\s*\(\s*(?:function\b[^(){}]*\([^()]*\)|\([^()]*\)\s*=>)\s*$`)
	namedFunction = regexp.MustCompile(`\bfunction\b[^(){}]*\([^{}]*\)\s*$`)
	flowHead      = regexp.MustCompile(`\b(?:if|for|while|switch|catch|with)\s*\((?:[^()]|\((?:[^()]|\([^()]*\))*\))*\)\s*$`)
	classHead     = regexp.MustCompile(`\bclass\b[^(){};]*$`)
	parameters    = regexp.MustCompile(`(\w*)\s*\(([^()]*)\)\s*(?:=>|\{)`)
)

// headerBytes is as much of what stands before a "{" as is read to tell what it opens.
const headerBytes = 300

// deferred says whether the "{" at the end of this text opens something that runs later, if at all: a function or a method not called where it stands.
func deferred(before string) bool {
	head := before[max(0, len(before)-headerBytes):]
	switch trimmed := strings.TrimRight(head, " \t\r\n"); {
	case calledHere.MatchString(head):
		return false
	// What a class's body says runs when one is made.
	case classHead.MatchString(head):
		return true
	case strings.HasSuffix(trimmed, "=>") || namedFunction.MatchString(head):
		return true
	default:
		return strings.HasSuffix(trimmed, ")") && !flowHead.MatchString(head)
	}
}

// reach says of each byte of a script how many braces are round it and whether it waits in a function. False when the braces do not pair, as with one in a pattern.
func reach(script string) (depth []int, later []bool, ok bool) {
	depth, later = make([]int, len(script)), make([]bool, len(script))
	var open []bool
	waiting := 0
	for i := range len(script) {
		if script[i] == '}' {
			if len(open) == 0 {
				return nil, nil, false
			}
			if open[len(open)-1] {
				waiting--
			}
			open = open[:len(open)-1]
		}
		depth[i], later[i] = len(open), waiting > 0
		if script[i] == '{' {
			waits := deferred(script[:i])
			if waits {
				waiting++
			}
			open = append(open, waits)
		}
	}
	return depth, later, len(open) == 0
}

// boundAgain says whether a name is also given elsewhere, as another variable or a parameter: which one a use means is then not told apart here.
func boundAgain(script, name string) bool {
	word := `(?:^|[^\w$])` + regexp.QuoteMeta(name) + `(?:[^\w$]|$)`
	declared := regexp.MustCompile(`\b(?:const|let|var|function|class)\s+` + regexp.QuoteMeta(name) + `(?:[^\w$]|$)`)
	apart := regexp.MustCompile(`\b(?:const|let|var)\s*[\[{][^=;]*[^\w$.]` + regexp.QuoteMeta(name) + `[^\w$]`)
	alone := regexp.MustCompile(`(?:^|[^\w$.])` + regexp.QuoteMeta(name) + `\s*=>`)
	if len(declared.FindAllStringIndex(script, 2)) > 1 || apart.MatchString(script) || alone.MatchString(script) {
		return true
	}
	named := regexp.MustCompile(word)
	return slices.ContainsFunc(parameters.FindAllStringSubmatch(script, -1), func(m []string) bool {
		return !slices.Contains([]string{"if", "for", "while", "switch"}, m[1]) && named.MatchString(m[2])
	})
}

// opensBlock says whether a "{" after this text opens a block of statements, and not a thing written out.
var opensBlock = regexp.MustCompile(`(?:^|[;{}]|\)|=>|\b(?:else|try|do|finally))\s*$`)

// statementOf is the statement that a place of a script stands in, up to that place: back over whole brackets and things written out, to a ";" or a block.
func statementOf(script string, at int) string {
	// Where each bracket that is closed and not yet opened stands.
	var closed []int
	for i := at - 1; i >= 0; i-- {
		switch script[i] {
		case ')', ']', '}':
			closed = append(closed, i)
		case '(', '[', '{':
			// A block, closed again or one that the place stands in, is where its statement begins.
			from := i
			if len(closed) > 0 {
				from, closed = closed[len(closed)-1], closed[:len(closed)-1]
			}
			if script[i] == '{' && opensBlock.MatchString(script[max(0, i-headerBytes):i]) {
				return script[from+1 : at]
			}
		case ';':
			if len(closed) == 0 {
				return script[i+1 : at]
			}
		}
	}
	return script[:at]
}

// isUse says whether the name at this place reads the variable where it stands, and not in an arrow that runs later.
func isUse(script string, at, end int) bool {
	return isRead(script, at, end) && !strings.Contains(statementOf(script, at), "=>")
}

// isRead says whether the name at this place is the variable: not a member, a key or a method's name.
func isRead(script string, at, end int) bool {
	before, after := strings.TrimRight(script[:at], " \t\r\n"), strings.TrimLeft(script[end:], " \t\r\n")
	member := strings.HasSuffix(before, ".") && !strings.HasSuffix(before, "...")
	key := strings.HasPrefix(after, ":") && (strings.HasSuffix(before, "{") || strings.HasSuffix(before, ","))
	return !member && !key
}

// early is a use of a name before the line that declares it, by their places in the script.
type early struct {
	name      string
	use, line int
}

// earlyUses are the places of a script that are sure to stop it because what they read is not made yet.
func earlyUses(script string) []early {
	depth, later, ok := reach(script)
	if !ok {
		return nil
	}
	var found []early
	for _, m := range declares.FindAllStringSubmatchIndex(script, -1) {
		name := script[m[2]:m[3]]
		if depth[m[2]] > 0 || boundAgain(script, name) {
			continue
		}
		uses := regexp.MustCompile(`(?:^|[^\w$])(` + regexp.QuoteMeta(name) + `)(?:[^\w$]|$)`)
		for _, u := range uses.FindAllStringSubmatchIndex(script[:m[2]], -1) {
			if !later[u[2]] && isUse(script, u[2], u[3]) {
				found = append(found, early{name: name, use: u[2], line: m[2]})
				break
			}
		}
	}
	slices.SortFunc(found, func(a, b early) int { return a.use - b.use })
	return found[:min(len(found), maxFaults)]
}
