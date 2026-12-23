package panels

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"llm-proxy-stacks/agents/pick"
)

// Ranking and adding up without a script (ADR-0174). A piece that reads a list may order its rows, keep the first of them and, as a number, add one of their
// values up. The work is done here, on the whole list, each time the panel is read. A row without a value is never taken for a zero: it goes last, it is left
// out of a total, and the piece says so.

// Total is what a number piece makes of one value of each row.
type Total string

// The totals.
const (
	TotalSum   Total = "sum"
	TotalAvg   Total = "avg"
	TotalMin   Total = "min"
	TotalMax   Total = "max"
	TotalCount Total = "count" // of the rows, whatever they hold
)

// Totals lists every total, in the order a refusal names them.
var Totals = []Total{TotalSum, TotalAvg, TotalMin, TotalMax, TotalCount}

// MaxTop is the most rows a piece may keep with top.
const MaxTop = 50

// sorting is the path a piece's rows are ordered by, and whether the largest comes first.
func (pc Piece) sorting() (path string, down bool) {
	path, down = strings.CutPrefix(pc.Sort, "-")
	return path, down
}

// validateRank holds sort, top and total to the kinds they mean something for.
func (pc Piece) validateRank() error {
	if pc.Total != "" && pc.Kind != KindNumber {
		return invalid("only a number has a total; a %s has sort and top", cut(string(pc.Kind), 20))
	}
	if fault := rankFault(pc.Top, pc.Total); fault != "" {
		return invalid("%s", fault)
	}
	path, _ := pc.sorting()
	switch {
	case pc.Sort == "" && pc.Top == 0:
		return nil
	case !pc.ShowsRows():
		return invalid("sort and top are for a list, a table or a chart, or for a number with a total")
	case path == "" && pc.Sort != "":
		return invalid("sort must name a key of the rows, such as size, or -size for the largest first")
	}
	return nil
}

// rankFault is why top or total is none, or "".
func rankFault(top int, total Total) string {
	switch {
	case total != "" && !slices.Contains(Totals, total):
		return fmt.Sprintf("%q is not a total; use one of sum, avg, min, max, count", cut(string(total), 20))
	case top < 0 || top > MaxTop:
		return fmt.Sprintf("top must be 1 to %d", MaxTop)
	}
	return ""
}

// ShowsRows says whether the piece shows something of each row of a list, and not one value or how many rows there are.
func (pc Piece) ShowsRows() bool {
	return pc.Kind == KindList || pc.Kind == KindTable || pc.Kind == KindChart || pc.Total != ""
}

// rankPaths is the paths in each row that ordering and adding up read.
func (pc Piece) rankPaths() []string {
	path, _ := pc.sorting()
	if pc.Total != "" {
		return []string{path, pc.Value}
	}
	return []string{path}
}

// ranked is the list the piece shows: its rows in order and cut to top. note says what a reader must know of it; problem is why it cannot be ordered. The list
// itself is not changed: other pieces read the same answer.
func ranked(pc Piece, got any) (out any, note, problem string) {
	rows, ok := items(got)
	if !ok || pc.Sort == "" && pc.Top == 0 || len(rows) == 0 {
		return got, "", ""
	}
	all := len(rows)
	if pc.Sort != "" {
		if rows, note, problem = ordered(pc, rows); problem != "" {
			return got, "", problem
		}
	}
	if pc.Top > 0 && pc.Top < all {
		rows = rows[:pc.Top]
		switch {
		case pc.Total != "":
			note = strings.TrimSpace(note + fmt.Sprintf(" Of the first %d of %d rows.", pc.Top, all))
		case pc.Sort == "": // nobody ranked these: the card must not pass for a ranking
			note = fmt.Sprintf("The first %d of %d rows, in the order they came.", pc.Top, all)
		}
	}
	return rows, note, ""
}

// ordered is the rows by the value at the piece's sort path. Rows with an equal value keep their order, and rows with nothing to compare are last either way.
func ordered(pc Piece, rows []any) (out []any, note, problem string) {
	path, down := pc.sorting()
	if !slices.ContainsFunc(rows, func(row any) bool { _, ok := rowValue(path, row); return ok }) {
		return nil, "", "no row has anything at " + quotePath(path) + " to sort by" + rowKeys(rows) + howRanked(path, rows)
	}
	if mixed := rowUnits(path, rows); len(mixed) > 1 {
		return nil, "", "the rows are in different units (" + strings.Join(mixed, ", ") + "), so they cannot be compared"
	}
	keys := sortKeys(path, rows)
	at := make([]int, len(rows))
	empty := 0
	for i := range at {
		at[i] = i
		if keys[i].empty {
			empty++
		}
	}
	slices.SortStableFunc(at, func(a, b int) int { return keys[a].compare(keys[b], down) })
	out = make([]any, len(rows))
	for i, from := range at {
		out[i] = rows[from]
	}
	return out, leftOut(empty, len(rows), "nothing to sort by", "last"), ""
}

// leftOut says how many rows had no value, or "".
func leftOut(n, all int, lack, where string) string {
	switch n {
	case 0:
		return ""
	case 1:
		return fmt.Sprintf("1 of %d rows has %s and is %s.", all, lack, where)
	}
	return fmt.Sprintf("%d of %d rows have %s and are %s.", n, all, lack, where)
}

// sortKey is what one row is ordered by: a number (a time is one) or a text.
type sortKey struct {
	empty bool
	num   float64
	text  string
}

func (k sortKey) compare(o sortKey, down bool) int {
	switch {
	case k.empty || o.empty:
		return boolInt(k.empty) - boolInt(o.empty) // last, whichever way the rest goes
	case down:
		return o.compare(k, false)
	case k.num < o.num:
		return -1
	case k.num > o.num:
		return 1
	}
	return strings.Compare(k.text, o.text)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// sortKeys reads each row's value as what the values are together: numbers when the answer writes a number anywhere, or when every text is one; times when every
// text is one; else texts. "1917" among film titles is a title, so one text that reads as a number decides nothing.
func sortKeys(path string, rows []any) []sortKey {
	values := make([]any, len(rows))
	written, numbers, times := false, true, true
	for i, row := range rows {
		v, _ := rowValue(path, row)
		if nothing(v) {
			continue
		}
		values[i] = v
		_, isNumber := v.(float64)
		_, reads := strictNumber(v)
		_, isTime := timeOf(v)
		written, numbers, times = written || isNumber, numbers && reads, times && isTime
	}
	read := func(v any) sortKey { return sortKey{text: strings.ToLower(display(v))} }
	switch {
	case written || numbers:
		read = func(v any) sortKey { n, ok := strictNumber(v); return sortKey{num: n, empty: !ok} }
	case times:
		read = func(v any) sortKey { n, ok := timeOf(v); return sortKey{num: n, empty: !ok} }
	}
	keys := make([]sortKey, len(rows))
	for i, v := range values {
		if v == nil {
			keys[i] = sortKey{empty: true}
			continue
		}
		keys[i] = read(v)
	}
	return keys
}

// noValue are the texts a service writes where it has no value.
var noValue = []string{"", "-", "--", "—", "n/a", "na", "null", "none", "unknown", "unavailable"}

func nothing(v any) bool {
	s, isText := v.(string)
	return v == nil || isText && slices.Contains(noValue, strings.ToLower(strings.TrimSpace(s)))
}

// strictNumber is a number, or a text that is one and nothing more: "12 films" and "1,234" are not read as 12 and 1.
func strictNumber(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case string:
		var n *float64
		if json.Unmarshal([]byte(strings.TrimSpace(t)), &n) == nil && n != nil {
			return *n, true
		}
	}
	return 0, false
}

// timeOf is a full time or a date as a number to compare by.
func timeOf(v any) (float64, bool) {
	s, _ := v.(string)
	for _, layout := range []string{time.RFC3339, time.DateOnly} {
		if at, err := time.Parse(layout, strings.TrimSpace(s)); err == nil {
			return float64(at.UnixMicro()), true // exact in a float64 for any year of four digits
		}
	}
	return 0, false
}

// rowValue is the value at path in a row. A row that is one plain value is its own: path is then "" or "value".
func rowValue(path string, row any) (any, bool) {
	if path == "value" && plain(row) {
		return row, true
	}
	return get(path, row)
}

// rowUnits is the units the rows give beside the value at path, as a source's named values do ({"label", "value", "unit"}), sorted.
func rowUnits(path string, rows []any) []string {
	base, ok := strings.CutSuffix("."+path, ".value")
	if !ok {
		return nil
	}
	var out []string
	for _, row := range rows {
		v, _ := rowValue(path, row)
		u, _ := get(strings.TrimPrefix(base+".unit", "."), row)
		if name, isText := u.(string); isText && name != "" && !nothing(v) && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// drawTotal shows the piece's total of the rows it was given.
func drawTotal(v *PieceView, got any, pc Piece, answered map[string]string) {
	v.Unit = ""
	rows, ok := items(got)
	if !ok {
		v.Problem = "the answer at " + quotePath(pc.Path) + " is not a list"
		return
	}
	if pc.Total == TotalCount {
		drawNumber(v, float64(len(rows)), "")
		return
	}
	nums := numbersAt(pc.Value, rows)
	switch {
	case len(rows) == 0 && pc.Total != TotalSum:
		v.Note = "The list is empty."
		return
	case len(rows) > 0 && len(nums) == 0:
		v.Problem = "no row has a number at " + quotePath(pc.Value) + rowKeys(rows)
		return
	}
	own := rowUnits(pc.Value, rows)
	if len(own) > 1 {
		v.Problem = "the rows are in different units (" + strings.Join(own, ", ") + "), so they have no total"
		return
	}
	n := pc.Total.of(nums)
	if math.IsInf(n, 0) {
		v.Problem = "the total is too large to show"
		return
	}
	v.Note = strings.TrimSpace(leftOut(len(rows)-len(nums), len(rows), "no number", "left out") + " " + v.Note)
	v.Unit = totalUnit(pc, own, answered)
	drawNumber(v, n, v.Unit)
}

// numbersAt is the number at path in each row that has one.
func numbersAt(path string, rows []any) []float64 {
	var out []float64
	for _, row := range rows {
		value, _ := rowValue(path, row)
		if n, ok := strictNumber(value); ok {
			out = append(out, n)
		}
	}
	return out
}

// totalUnit is the unit of the values added up: what the rows or the answer say wins over what a draft wrote, as in a table.
func totalUnit(pc Piece, own []string, answered map[string]string) string {
	if len(own) == 1 {
		return own[0]
	}
	if u, ok := answered[pc.Value]; ok {
		return u
	}
	return pc.Unit
}

func (t Total) of(nums []float64) float64 {
	switch t {
	case TotalMin:
		return slices.Min(nums)
	case TotalMax:
		return slices.Max(nums)
	}
	sum := 0.0
	for _, n := range nums {
		sum += n
	}
	if t == TotalAvg {
		sum /= float64(len(nums))
	}
	return tidy(sum)
}

// tidy drops the digits only the adding made (0.1 + 0.2 is 0.3); a whole number is exact as it is.
func tidy(n float64) float64 {
	if n == math.Trunc(n) {
		return n
	}
	out, err := strconv.ParseFloat(strconv.FormatFloat(n, 'g', 15, 64), 64)
	if err != nil {
		return n
	}
	return out
}

// validPath is why raw is not a path the grammar of pick reads, or nil.
func validPath(raw string) error {
	if _, err := pick.Parse(raw); err != nil {
		return fmt.Errorf("%w: %q: %s", ErrInvalid, cut(raw, 80), strings.TrimPrefix(err.Error(), pick.ErrInvalid.Error()+": "))
	}
	return nil
}
