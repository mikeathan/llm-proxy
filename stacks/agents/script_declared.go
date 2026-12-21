package agents

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/agents/pick"
	"llm-proxy-stacks/agents/sources"
)

// maxDeclaredUnit is the longest unit a piece may carry (panels.Piece).
const maxDeclaredUnit = 16

// declaredValue is a value a script was built to read, as whoever named it declared it: its label, its unit, and the numbers it holds in the script's
// input now. It lets a panel draw the unit of a number the script printed as it read it.
type declaredValue struct {
	label, unit string
	numbers     []float64
}

// declaredInCalls are the values with a unit that the calls of a script name, read from the script's input (the answers joined by call name).
func declaredInCalls(calls []scriptCall, input json.RawMessage) []declaredValue {
	var doc map[string]any
	if json.Unmarshal(input, &doc) != nil {
		return nil
	}
	var out []declaredValue
	for _, c := range calls {
		for _, f := range c.Fields {
			out = appendDeclared(out, f, doc[c.Name])
		}
	}
	return out
}

// declaredInRead are the values with a unit that a saved read names, read from its answer.
func declaredInRead(rd sources.Read, input json.RawMessage) []declaredValue {
	var body any
	if json.Unmarshal(input, &body) != nil {
		return nil
	}
	var out []declaredValue
	for _, f := range rd.Fields {
		out = appendDeclared(out, mcpclient.ReadField{Label: f.Label, Path: f.Path, Unit: f.Unit}, body)
	}
	return out
}

// declaredBy are the declared values of a saved script, whatever it was built over.
func declaredBy(set settings, sc savedScript, input json.RawMessage) []declaredValue {
	switch {
	case sc.fromCalls():
		return declaredInCalls(sc.Calls, input)
	case sc.fromMCP():
		rd, _ := readOf(mcpScriptReads(set, sc.Source), sc.Read)
		return declaredInRead(rd, input)
	}
	src, _ := sourceNamed(set, sc.Source)
	rd, _ := src.ReadNamed(sc.Read)
	return declaredInRead(rd, input)
}

func appendDeclared(list []declaredValue, f mcpclient.ReadField, body any) []declaredValue {
	unit := strings.TrimSpace(f.Unit)
	if unit == "" || utf8.RuneCountInString(unit) > maxDeclaredUnit {
		return list
	}
	p, err := pick.Parse(f.Path)
	if err != nil {
		return list
	}
	got, _ := p.Get(body)
	if numbers := numbersIn(got); len(numbers) > 0 {
		list = append(list, declaredValue{label: letters(f.Label), unit: unit, numbers: numbers})
	}
	return list
}

// numbersIn is a number, or the numbers of a list (what a [*] path reads).
func numbersIn(v any) []float64 {
	switch x := v.(type) {
	case float64:
		return []float64{x}
	case []any:
		var out []float64
		for _, e := range x {
			if n, ok := e.(float64); ok {
				out = append(out, n)
			}
		}
		return out
	}
	return nil
}

// withDeclaredUnits gives each number piece, and each number column, that has no unit the unit of the declared value it repeats.
func withDeclaredUnits(p panels.Panel, output json.RawMessage, declared []declaredValue) panels.Panel {
	var body any
	if len(declared) == 0 || json.Unmarshal(output, &body) != nil {
		return p
	}
	for i := range p.Pieces {
		pc := &p.Pieces[i]
		path, err := pick.Parse(pc.Path)
		if err != nil {
			continue
		}
		got, _ := path.Get(body)
		switch pc.Kind {
		case panels.KindNumber:
			if n, ok := got.(float64); ok && pc.Unit == "" {
				pc.Unit = unitOf(pc.Path+" "+pc.Title, n, declared)
			}
		case panels.KindTable:
			rows, _ := got.([]any)
			columnUnits(pc.Columns, rows, declared)
		}
	}
	return p
}

// columnUnits looks at the first number of each column.
func columnUnits(columns []panels.Column, rows []any, declared []declaredValue) {
	for i := range columns {
		for _, row := range rows {
			rec, _ := row.(map[string]any)
			n, ok := rec[columns[i].Path].(float64)
			if !ok {
				continue
			}
			if columns[i].Unit == "" {
				columns[i].Unit = unitOf(columns[i].Path, n, declared)
			}
			break
		}
	}
}

// unitOf is the unit of the declared value a printed number is: the name it was printed under holds the value's label, and the number is that value,
// rounded or not. Both are needed, so a script that converted the value (to another unit), summed or counted gets no unit rather than a wrong one. Two
// declared values that both fit and disagree give none.
func unitOf(name string, printed float64, declared []declaredValue) string {
	name = letters(name)
	unit := ""
	for _, d := range declared {
		if d.label == "" || !strings.Contains(name, d.label) || !d.holds(printed) {
			continue
		}
		if unit != "" && unit != d.unit {
			return ""
		}
		unit = d.unit
	}
	return unit
}

func (d declaredValue) holds(printed float64) bool {
	for _, n := range d.numbers {
		if n == printed || roundedAs(n, printed) {
			return true
		}
	}
	return false
}

// roundedAs says printed is n rounded to the decimals printed has.
func roundedAs(n, printed float64) bool {
	text := strconv.FormatFloat(printed, 'f', -1, 64)
	decimals := 0
	if at := strings.IndexByte(text, '.'); at >= 0 {
		decimals = len(text) - at - 1
	}
	scale := math.Pow10(decimals)
	return math.Abs(n*scale-printed*scale) <= 0.5+1e-9
}

// letters is a name reduced to its letters and digits in lower case, so "Garden temperature", "garden_temperature" and "gardenTemperature" compare.
func letters(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}
