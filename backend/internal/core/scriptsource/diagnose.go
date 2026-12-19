package scriptsource

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Diagnosis is all that is said of a script that crashed: the kind of Python error, from a fixed list, and the line of the script it happened on. The
// error's own message is never kept, because it can quote a value of the owner's data ("invalid literal ... 'abc'"), and neither is any other text
// of the run: the script and its output are untrusted (ADR-0152).
type Diagnosis struct {
	// Class is a Python error name from knownErrors; "" when the run's error text had none that is on the list.
	Class string
	// Line is the 1-based line of the script the error was raised on; 0 when it could not be read.
	Line int
}

// knownErrors are the error names a Diagnosis may carry. Anything else (a name the script made up, or text that is not a traceback) is left out.
var knownErrors = map[string]bool{
	"KeyError": true, "IndexError": true, "TypeError": true, "ValueError": true, "AttributeError": true, "ZeroDivisionError": true,
	"NameError": true, "UnboundLocalError": true, "SyntaxError": true, "IndentationError": true, "RecursionError": true, "OverflowError": true,
	"MemoryError": true, "AssertionError": true, "StopIteration": true, "JSONDecodeError": true, "UnicodeDecodeError": true,
	"UnicodeEncodeError": true, "ImportError": true, "ModuleNotFoundError": true, "NotImplementedError": true, "LookupError": true,
	"ArithmeticError": true, "RuntimeError": true, "SystemExit": true,
}

var scriptLine = regexp.MustCompile(`File "[^"]*script\.py", line (\d+)`)

// maxSourceRunes bounds the line of the script shown with a diagnosis.
const maxSourceRunes = 120

// Diagnose reads the error text of a crashed run (the program's last lines, joined by " | ") for the error name and the script line. It trusts nothing in
// the text but those two things.
func Diagnose(errText string) Diagnosis {
	var d Diagnosis
	if all := scriptLine.FindAllStringSubmatch(errText, -1); len(all) > 0 {
		d.Line, _ = strconv.Atoi(all[len(all)-1][1])
	}
	parts := strings.Split(errText, " | ")
	for i := len(parts) - 1; i >= 0; i-- {
		head, _, found := strings.Cut(strings.TrimSpace(parts[i]), ":")
		name := head[strings.LastIndex(head, ".")+1:]
		if found && knownErrors[name] {
			d.Class = name
			break
		}
	}
	return d
}

// Source is the line of code the error was raised on, trimmed and cut, or "" when it is not known.
func (d Diagnosis) Source(code string) string {
	if d.Line < 1 {
		return ""
	}
	lines := strings.Split(code, "\n")
	if d.Line > len(lines) {
		return ""
	}
	line := strings.Join(strings.Fields(lines[d.Line-1]), " ")
	if r := []rune(line); len(r) > maxSourceRunes {
		line = string(r[:maxSourceRunes]) + "…"
	}
	return line
}

// Describe is the diagnosis as one plain line for the owner and for the builder's second try: "KeyError on line 12: x = it["a"]". Empty when nothing
// is known. The line of code is the model's own, shown as text only.
func (d Diagnosis) Describe(code string) string {
	if d.Class == "" && d.Line < 1 {
		return ""
	}
	out := d.Class
	if out == "" {
		out = "an error"
	}
	if d.Line > 0 {
		out += fmt.Sprintf(" on line %d", d.Line)
		if src := d.Source(code); src != "" {
			out += ": " + src
		}
	}
	return out
}

// FailedError is ErrScriptFailed with what may be said of the crash. errors.Is(err, ErrScriptFailed) still holds, and its text is still the fixed
// sentence, so a caller that does not look for the diagnosis shows nothing more than before.
type FailedError struct{ Diagnosis }

func (*FailedError) Error() string { return ErrScriptFailed.Error() }

// Unwrap lets errors.Is find ErrScriptFailed.
func (*FailedError) Unwrap() error { return ErrScriptFailed }
