// Package panels is the Agents stack's panels (plan sources-and-panels): a card on the dashboard made of a few pieces, each the answer of one
// tool the stack offers (an MCP server's tool or an HTTP source), called with arguments fixed when the owner saved the panel. A panel is data:
// the screen draws it with one renderer, as text, and nothing in it runs.
package panels

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"llm-proxy-stacks/agents/pick"
	"llm-proxy-stacks/agents/units"
	"llm-proxy-stacks/sdk"
)

// Kind is what a piece shows (owner decision P4).
type Kind string

// The kinds of piece.
const (
	KindNumber Kind = "number"
	KindStatus Kind = "status"
	KindText   Kind = "text"
	KindList   Kind = "list"
	KindTable  Kind = "table"
	KindChart  Kind = "chart"
	KindImage  Kind = "image"
)

// Kinds lists every kind, in the order a form offers them.
var Kinds = []Kind{KindNumber, KindStatus, KindText, KindList, KindTable, KindChart, KindImage}

// The bounds on a panel and on what a refresh keeps.
const (
	MaxPanels     = 24
	MaxPieces     = 8
	MaxIDLen      = 34 // the card id is "panel-" + id, at most the dashboard's 40
	MaxTitleLen   = 60
	maxArgsBytes  = 4096
	maxColumns    = 8
	maxGood       = 8
	MaxItems      = 50
	MaxTableRows  = 500 // a table sorts in the card, so it must hold the whole list, not its first page
	MaxPoints     = 500
	maxCellRunes  = 200
	MinEvery      = 30
	MaxEvery      = 24 * 60 * 60
	DefaultEvery  = 60
	CardPrefix    = "panel-"
	maxTextRunes  = 2000
	maxValueRunes = 200
	// MaxActions bounds a panel's buttons; maxActionLabel each button's label (ADR-0099).
	MaxActions     = 4
	maxActionLabel = 30
)

// ErrInvalid starts every refusal of a panel.
var ErrInvalid = errors.New("the panel is not valid")

var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// WidgetIDLen is the length of a widget's id: the start of the SHA-256 of its code, in hex.
const WidgetIDLen = 32

var widgetIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Column is one column of a table: its heading, where its cell is in a row, and its unit.
type Column struct {
	Label string `json:"label"`
	Path  string `json:"path"`
	Unit  string `json:"unit,omitempty"`
}

// Piece is one part of a panel. Tool and Args are fixed when the panel is saved; the paths say what to show from the answer:
// number, status and text read Path; list, table and chart read a list at Path and, in each item, Label and Value (list), the Columns
// (table) or X and Value (chart).
type Piece struct {
	Kind    Kind            `json:"kind"`
	Title   string          `json:"title"`
	Tool    string          `json:"tool"`
	Args    json.RawMessage `json:"args,omitempty"`
	Path    string          `json:"path,omitempty"`
	Unit    string          `json:"unit,omitempty"`
	Good    []string        `json:"good,omitempty"`
	Label   string          `json:"label,omitempty"`
	Value   string          `json:"value,omitempty"`
	X       string          `json:"x,omitempty"`
	Columns []Column        `json:"columns,omitempty"`
	// Time is the path of the reading's own time in the answer, shown as "as of" beside the piece; empty when the answer has none.
	Time string `json:"time,omitempty"`
	// Sort orders the rows of a list by a path in each row, the largest first with a leading "-"; Top keeps that many of them; Total makes a number of the
	// rows' Value (rank.go, ADR-0174).
	Sort  string `json:"sort,omitempty"`
	Top   int    `json:"top,omitempty"`
	Total Total  `json:"total,omitempty"`
}

// Action is one button of a panel (ADR-0099): one MCP tool and the arguments it is always called with, fixed when the owner saved the panel.
// It runs only when the owner presses it and confirms with the passphrase; drawing the panel never runs it.
type Action struct {
	Label string          `json:"label"`
	Tool  string          `json:"tool"`
	Args  json.RawMessage `json:"args,omitempty"`
	// Inputs are values the owner types when pressing it (inputs.go); the fixed Args never hold them.
	Inputs []Input `json:"inputs,omitempty"`
}

// Panel is one saved panel. Every is the refresh period while the card is on screen; Manual reads it only when the card is first shown and
// when the owner presses Refresh.
type Panel struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Every   int      `json:"every,omitempty"`
	Manual  bool     `json:"manual,omitempty"`
	Pieces  []Piece  `json:"pieces"`
	Actions []Action `json:"actions,omitempty"`
	// Widget is the id of the code this panel runs instead of drawing pieces (ADR-0159). Its pieces, if any, are the readings the page hands that code
	// (ADR-0160), each by its title. It has no buttons.
	Widget string `json:"widget,omitempty"`
	// Choices are the lists the owner picks from on the card (choices.go, ADR-0162). Pieces hold the first option of each.
	Choices []Choice `json:"choices,omitempty"`
	// picked is the option Pick took of each list.
	picked []int
}

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// CardID is the dashboard card that shows a panel.
func CardID(id string) string { return CardPrefix + id }

// IDFrom makes an id from a title: lower-case words joined by hyphens, cut to the bound.
func IDFrom(title string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(title) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case b.Len() > 0 && !dash:
			b.WriteByte('-')
			dash = true
		}
	}
	id := strings.Trim(b.String(), "-")
	if len(id) > MaxIDLen {
		id = strings.Trim(id[:MaxIDLen], "-")
	}
	if id == "" {
		id = "panel"
	}
	return id
}

// Normalize trims what was typed, fills the id from the title and the period's default, and drops empty arguments.
func (p Panel) Normalize() Panel {
	p.Title = strings.Join(strings.Fields(p.Title), " ")
	p.ID = strings.TrimSpace(p.ID)
	if p.ID == "" {
		p.ID = IDFrom(p.Title)
	}
	if p.Every == 0 {
		p.Every = DefaultEvery
	}
	pieces := make([]Piece, len(p.Pieces))
	for i, pc := range p.Pieces {
		pc.Title = strings.Join(strings.Fields(pc.Title), " ")
		pc.Tool = strings.TrimSpace(pc.Tool)
		pc.Args = normalArgs(pc.Args)
		pc.Sort = strings.TrimSpace(pc.Sort)
		pieces[i] = pc
	}
	p.Pieces = pieces
	p.Choices = NormalChoices(p.Choices)
	p.Widget = strings.TrimSpace(p.Widget)
	if p.Widget != "" && len(p.Pieces) == 0 {
		p.Manual = true // there is nothing to read again
	}
	if len(p.Actions) > 0 {
		actions := make([]Action, len(p.Actions))
		for i, a := range p.Actions {
			actions[i] = Action{Label: strings.Join(strings.Fields(a.Label), " "), Tool: strings.TrimSpace(a.Tool), Args: normalArgs(a.Args), Inputs: normalInputs(a.Inputs)}
		}
		p.Actions = actions
	}
	return p
}

// NoArgs says whether arguments say nothing.
func NoArgs(args json.RawMessage) bool { return normalArgs(args) == nil }

// normalArgs drops arguments that say nothing (empty, null or an empty object).
func normalArgs(args json.RawMessage) json.RawMessage {
	if s := strings.TrimSpace(string(args)); s == "" || s == "null" || s == "{}" {
		return nil
	}
	return args
}

// Validate checks a panel against the tools a piece may call (offered says whether a name is one).
func (p Panel) Validate(offered func(tool string) bool) error {
	if len(p.ID) > MaxIDLen || !idPattern.MatchString(p.ID) {
		return invalid("the id must be lower-case letters, digits and hyphens, at most %d characters", MaxIDLen)
	}
	if n := utf8.RuneCountInString(p.Title); n == 0 || n > MaxTitleLen {
		return invalid("the title must be 1 to %d characters", MaxTitleLen)
	}
	if p.Every < MinEvery || p.Every > MaxEvery {
		return invalid("the refresh period must be from %d seconds to a day", MinEvery)
	}
	if p.Widget != "" {
		return p.validateWidget(offered)
	}
	if err := p.validatePieces(offered); err != nil {
		return err
	}
	if err := p.validateChoices(); err != nil {
		return err
	}
	return p.validateActions()
}

func (p Panel) validatePieces(offered func(tool string) bool) error {
	if len(p.Pieces) == 0 || len(p.Pieces) > MaxPieces {
		return invalid("a panel has 1 to %d pieces", MaxPieces)
	}
	// Every piece is checked before any is refused: told one fault at a time, a model spends its tries on them one by one (conv_20261223150830).
	var faults []string
	for i, pc := range p.Pieces {
		if err := pc.validate(offered); err != nil {
			faults = append(faults, fmt.Sprintf("%s (piece %d)", strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": "), i+1))
		}
	}
	if len(faults) > 0 {
		return invalid("%s", strings.Join(faults, "; "))
	}
	return nil
}

// validateWidget holds a widget to its code and, when it is given readings, each of them to what a piece must be. The code finds a reading by its title, so
// no two may share one.
func (p Panel) validateWidget(offered func(tool string) bool) error {
	if !widgetIDPattern.MatchString(p.Widget) {
		return invalid("that is not a widget's id")
	}
	if len(p.Actions) > 0 {
		return invalid("a widget has no buttons of its own")
	}
	if len(p.Choices) > 0 {
		return invalid("a widget has no choices of its own")
	}
	if len(p.Pieces) > MaxPieces {
		return invalid("a widget is given at most %d readings", MaxPieces)
	}
	titles := map[string]bool{}
	for i, pc := range p.Pieces {
		if err := pc.validate(offered); err != nil {
			return fmt.Errorf("%w (reading %d)", err, i+1)
		}
		if titles[pc.Title] {
			return invalid("two readings are called %q: give each its own title", cut(pc.Title, MaxTitleLen))
		}
		titles[pc.Title] = true
	}
	return nil
}

// validateActions holds the buttons to their shape; CheckActionTools says whether each one's tool may act.
func (p Panel) validateActions() error {
	if len(p.Actions) > MaxActions {
		return invalid("a panel has at most %d buttons", MaxActions)
	}
	for i, a := range p.Actions {
		if n := utf8.RuneCountInString(a.Label); n == 0 || n > maxActionLabel {
			return invalid("button %d needs a label of 1 to %d characters", i+1, maxActionLabel)
		}
		if a.Tool == "" {
			return invalid("button %d needs a tool", i+1)
		}
		if err := ValidArgs(a.Args); err != nil {
			return fmt.Errorf("%w (button %d)", err, i+1)
		}
		if err := a.validateInputs(); err != nil {
			return fmt.Errorf("%w (button %d)", err, i+1)
		}
	}
	return nil
}

// CheckActionTools refuses a button whose tool cannot act: a button calls a tool of an MCP server the stack offers now, never a guide or an
// HTTP source read (a read changes nothing). actable says whether a name is such a tool.
func (p Panel) CheckActionTools(actable func(tool string) bool) error {
	for i, a := range p.Actions {
		if !actable(a.Tool) {
			return invalid("button %d: %q is not a tool a button can call; it must be a tool of an MCP server that is offered now", i+1, cut(a.Tool, 80))
		}
	}
	return nil
}

// ValidArgs checks fixed arguments: a JSON object of bounded size, or none.
func ValidArgs(args json.RawMessage) error {
	if len(args) > maxArgsBytes {
		return invalid("the arguments are larger than %d bytes", maxArgsBytes)
	}
	if args != nil {
		var obj map[string]any
		if json.Unmarshal(args, &obj) != nil {
			return invalid("args must be an object holding the tool's arguments, such as {\"name\":\"value\"}, not text or a list")
		}
	}
	return nil
}

func (pc Piece) validate(offered func(string) bool) error {
	if n := utf8.RuneCountInString(pc.Title); n == 0 || n > MaxTitleLen {
		return invalid("a piece needs a title of 1 to %d characters", MaxTitleLen)
	}
	if pc.Tool == "" || !offered(pc.Tool) {
		return invalid("%q is not a tool a panel can read; it must be a tool of an MCP server, an HTTP source or a read of the core that is offered now", cut(pc.Tool, 80))
	}
	if err := ValidArgs(pc.Args); err != nil {
		return err
	}
	if utf8.RuneCountInString(pc.Unit) > 16 {
		return invalid("a unit is at most 16 characters")
	}
	if len(pc.Good) > maxGood {
		return invalid("at most %d good values", maxGood)
	}
	if err := pc.validateRank(); err != nil {
		return err
	}
	return pc.validatePaths()
}

func (pc Piece) validatePaths() error {
	paths, err := pc.kindPaths()
	if err != nil {
		return err
	}
	for _, raw := range paths {
		if err := validPath(raw); err != nil {
			return err
		}
	}
	return nil
}

// kindPaths is every path the piece's kind reads, after the kind's own checks.
func (pc Piece) kindPaths() ([]string, error) {
	paths := append([]string{pc.Path}, pc.rankPaths()...)
	if pc.Time != "" {
		paths = append(paths, pc.Time)
	}
	switch pc.Kind {
	case KindNumber, KindStatus, KindText, KindImage:
		return paths, nil
	case KindList:
		return append(paths, pc.Label, pc.Value), nil
	case KindChart:
		if pc.Value == "" {
			return nil, invalid("a chart needs the value of each point")
		}
		return append(paths, pc.X, pc.Value), nil
	case KindTable:
		return pc.tablePaths(paths)
	default:
		return nil, invalid("%q is not a kind of piece; use one of number, status, text, list, table, chart, image", cut(string(pc.Kind), 20))
	}
}

func (pc Piece) tablePaths(paths []string) ([]string, error) {
	if len(pc.Columns) == 0 || len(pc.Columns) > maxColumns {
		return nil, invalid("a table has 1 to %d columns", maxColumns)
	}
	for _, c := range pc.Columns {
		if c.Label == "" || utf8.RuneCountInString(c.Label) > MaxTitleLen {
			return nil, invalid("a column needs a heading of 1 to %d characters", MaxTitleLen)
		}
		paths = append(paths, c.Path)
	}
	return paths, nil
}

// Caller runs one tool of the stack.
type Caller interface {
	Call(ctx context.Context, tool string, args json.RawMessage) (stacksdk.ToolResult, error)
}

// Item is one line of a list.
type Item struct {
	Label string `json:"label"`
	Value string `json:"value,omitempty"`
}

// Point is one point of a chart: X as the tool gave it (a time, a number or a label) and its value.
type Point struct {
	X any     `json:"x"`
	Y float64 `json:"y"`
}

// PieceView is what the screen draws for one piece. Every value is plain text or a number: nothing from a tool reaches the page as markup.
type PieceView struct {
	Kind   Kind     `json:"kind"`
	Title  string   `json:"title"`
	Value  string   `json:"value,omitempty"`
	Number *float64 `json:"number,omitempty"`
	// Raw is the number behind a Value written as a duration or a size, in the service's own unit: a widget draws a bar from it, a card shows Value.
	Raw     *float64   `json:"raw,omitempty"`
	Unit    string     `json:"unit,omitempty"`
	OK      *bool      `json:"ok,omitempty"`
	Items   []Item     `json:"items,omitempty"`
	Columns []string   `json:"columns,omitempty"`
	Rows    [][]string `json:"rows,omitempty"`
	// Keys is each cell's number (null for text) when the table has numbers, so a card sorts by value rather than by the cell's text.
	Keys   [][]*float64 `json:"keys,omitempty"`
	Points []Point      `json:"points,omitempty"`
	// Image is a picture as a data address (png, jpeg, gif or webp, checked by its bytes), the only way a picture reaches the page: the page's image rule allows data: and nothing from another server.
	Image string `json:"image,omitempty"`
	More  int    `json:"more,omitempty"`
	// At is the reading's own time from the answer (Piece.Time), as the tool gave it.
	At      string `json:"at,omitempty"`
	Problem string `json:"problem,omitempty"`
	// gap marks a problem that is only "the answer has nothing at the path": the tool answered, but with nothing there yet. Only a gap keeps
	// the last good reading; a call that failed, or a tool no longer offered, is a problem the owner must see.
	gap bool
	// lost marks a problem that is only "the tool did not answer this time" (TransientError): the service will probably answer at the next refresh,
	// so the last good reading is kept like a gap's, with the time it was read.
	lost bool
	// KeptAt is when the reading shown instead of a failed one was read, for a card that says how old it is; zero when nothing is kept.
	KeptAt time.Time `json:"kept_at,omitempty"`
	// Kept is why a refresh did not replace this reading: the piece shows its last good reading (with its own time in At) and the reason.
	Kept string `json:"kept,omitempty"`
	// Note is what a reader must know of the reading itself: the rows a ranking or a total had no value for.
	Note string `json:"note,omitempty"`
}

// View is a panel's data at one time.
type View struct {
	ID        string      `json:"id"`
	Title     string      `json:"title"`
	Every     int         `json:"every"`
	Manual    bool        `json:"manual,omitempty"`
	FetchedAt time.Time   `json:"fetched_at"`
	Pieces    []PieceView `json:"pieces"`
	// Actions are the panel's buttons with their exact calls, so the card's confirmation shows what a press runs.
	Actions []Action `json:"actions,omitempty"`
	// Widget is the id of the code to run instead of drawing the pieces, which are then the readings it is given.
	Widget string `json:"widget,omitempty"`
	// Choices are the panel's lists, each with the option these readings were read with.
	Choices []ChoiceView `json:"choices,omitempty"`
}

// KeepReadings returns the view with each piece whose answer had nothing at its path replaced by the same piece's last good reading from prev, noting why it
// was not refreshed. A tool that answers nothing for a while (a sensor silent for the window asked for) is a gap, not a broken panel; the
// reading's own time (At) still tells how old it is. A piece is the same piece when its position, kind and title match. With no earlier
// good reading the problem stays, so a draft or a new panel still says what is wrong.
func (v View) KeepReadings(prev View) View {
	out := v
	out.Pieces = slices.Clone(v.Pieces)
	for i, pv := range v.Pieces {
		if !(pv.gap || pv.lost) || i >= len(prev.Pieces) {
			continue
		}
		old := prev.Pieces[i]
		if old.Problem != "" || old.Kind != pv.Kind || old.Title != pv.Title {
			continue
		}
		if old.KeptAt.IsZero() {
			old.KeptAt = prev.FetchedAt
		}
		old.Kept = pv.Problem
		out.Pieces[i] = old
	}
	return out
}

// The health of a view, as one word.
const (
	HealthOK       = "ok"
	HealthDegraded = "degraded" // a piece shows its last good reading because the latest refresh found nothing
	HealthFailing  = "failing"  // a piece shows a problem
)

// Health is how the view stands: failing when any piece shows a problem, else degraded when any shows a kept reading, else ok.
func (v View) Health() string {
	health := HealthOK
	for _, pv := range v.Pieces {
		switch {
		case pv.Problem != "":
			return HealthFailing
		case pv.Kept != "":
			health = HealthDegraded
		}
	}
	return health
}

// TransientError is a failure of a tool that will probably pass by itself (a service that is restarting, a network blip): a caller returns it so a
// panel keeps the last good reading instead of a red card. A refusal is never transient, because only the owner can fix it.
type TransientError struct{ Message string }

func (e TransientError) Error() string { return e.Message }

// answer is one tool's answer, decoded.
type answer struct {
	body      any
	problem   string
	transient bool
}

// Resolve calls each distinct tool and arguments once and draws every piece from the answers.
func Resolve(ctx context.Context, p Panel, call Caller, now time.Time) View {
	view, _ := resolve(ctx, p, call, now)
	return view
}

// resolve is Resolve, with each piece's answer kept beside its view.
func resolve(ctx context.Context, p Panel, call Caller, now time.Time) (View, []answer) {
	answers := map[string]answer{}
	each := make([]answer, 0, len(p.Pieces))
	view := View{ID: p.ID, Title: p.Title, Every: p.Every, Manual: p.Manual, FetchedAt: now, Pieces: make([]PieceView, 0, len(p.Pieces)), Actions: p.Actions, Widget: p.Widget, Choices: p.choiceViews()}
	for _, pc := range p.Pieces {
		key := pc.Tool + "\x00" + string(pc.Args)
		a, ok := answers[key]
		if !ok {
			a = ask(ctx, call, pc)
			answers[key] = a
		}
		each = append(each, a)
		view.Pieces = append(view.Pieces, draw(pc, a))
	}
	return view, each
}

// Failure is one piece of a draft that showed nothing: why, and the start of what its tool answered, so the model can fix the draft.
type Failure struct {
	Piece   int    `json:"piece"`
	Title   string `json:"title"`
	Problem string `json:"problem"`
	Excerpt string `json:"excerpt,omitempty"`
	// Paths are plain values of the answer, when the path found nothing: the tool's own keys, so the model can fix the path and not guess a shape
	// (the first panel draft of a Nodeherder humidity reading dropped "data[0]"). A record of a list is named by its key (data[expose=battery]),
	// not by its position, and a record that holds nothing is never swapped for another's value (pick.Hints).
	Paths []string `json:"paths,omitempty"`
	// Stops is where the path stops resolving and what is there (an object's keys, an empty list); Names lists the records of the list the path
	// enters when none is called like the piece. Both are the tool's own words, built from its answer.
	Stops string `json:"stops,omitempty"`
	Names string `json:"names,omitempty"`
}

// maxSuggestedPaths bounds the paths a failure offers for a path that found nothing.
const maxSuggestedPaths = 5

// maxExcerptRunes bounds the start of an answer a failure carries back to the model.
const maxExcerptRunes = 600

// Check resolves a draft once and lists the pieces that showed nothing. An empty list is a value, not a failure: a list of what is playing
// may be empty now and full later. A column, or a list's label or value, that no row of a list with rows holds is one: it would be drawn as dashes.
func Check(ctx context.Context, p Panel, call Caller, now time.Time) []Failure {
	failures, _ := CheckView(ctx, p, call, now)
	return failures
}

// CheckView is Check with what the pieces showed, so that nothing is read twice for it.
func CheckView(ctx context.Context, p Panel, call Caller, now time.Time) ([]Failure, View) {
	view, answers := resolve(ctx, p, call, now)
	var out []Failure
	for i, pv := range view.Pieces {
		if pv.Problem == "" {
			pv.Problem = emptyParts(p.Pieces[i], answers[i].body)
		}
		if pv.Problem == "" {
			continue
		}
		f := Failure{Piece: i + 1, Title: pv.Title, Problem: pv.Problem + whereRows(p.Pieces[i], answers[i].body)}
		if answers[i].body != nil {
			f.Excerpt = cut(display(answers[i].body), maxExcerptRunes)
			if pv.gap {
				h := pick.Hints(answers[i].body, p.Pieces[i].Path, p.Pieces[i].Title, maxSuggestedPaths)
				f.Paths, f.Stops, f.Names = h.Paths, cut(h.Stops, maxExcerptRunes), cut(h.Names, maxExcerptRunes)
			}
		}
		out = append(out, f)
	}
	return out, view
}

// Numbers is the single numbers that a panel shows, as a card writes them: "Total size 29.1 GB". Texts of an answer are left out.
func (v View) Numbers() (out []string) {
	for _, pv := range v.Pieces {
		if pv.Kind != KindNumber || pv.Problem != "" || pv.Number == nil && pv.Raw == nil {
			continue
		}
		value := pv.Value
		if value == "" {
			value = strconv.FormatFloat(*pv.Number, 'f', -1, 64)
		}
		out = append(out, strings.TrimSpace(cut(pv.Title, MaxTitleLen)+" "+value+" "+pv.Unit))
	}
	return out
}

// maxKeysNamed bounds the keys of a row a refusal names.
const maxKeysNamed = 20

// emptyParts says which paths of a table's or a list's rows no row holds, with the keys the rows do have, or "". A key that is there with no value now is a
// reading, not a fault.
func emptyParts(pc Piece, body any) string {
	parts := pc.Columns
	if pc.Kind == KindList {
		parts = []Column{{Label: "label", Path: pc.Label}, {Label: "value", Path: pc.Value}}
	}
	got, _ := get(pc.Path, body)
	rows, _ := items(got)
	if (pc.Kind != KindTable && pc.Kind != KindList) || len(rows) == 0 {
		return ""
	}
	if pc.Kind == KindList && pc.Label == "" && !slices.ContainsFunc(rows, plain) {
		return "each row is a record, not one text: name the key that labels it in label" + rowKeys(rows)
	}
	var empty []string
	how := ""
	for _, c := range parts {
		held := func(row any) bool { _, ok := get(c.Path, row); return ok }
		if c.Path != "" && !slices.ContainsFunc(rows, held) {
			empty = append(empty, fmt.Sprintf("%s (path %s)", cut(c.Label, MaxTitleLen), quotePath(c.Path)))
			how = cmp.Or(how, howRanked(c.Label, rows))
		}
	}
	if len(empty) == 0 {
		return ""
	}
	return "no row has anything for " + strings.Join(empty, ", ") + rowKeys(rows) + how
}

// rowKeys names the keys the rows have, the tool's own words, so a wrong path is corrected and not guessed again.
func rowKeys(rows []any) string {
	seen := map[string]bool{}
	for _, row := range rows {
		m, _ := row.(map[string]any)
		for k := range m {
			seen[k] = true
		}
	}
	if len(seen) == 0 {
		return ""
	}
	keys := slices.Sorted(maps.Keys(seen))
	return "; the rows have the keys " + cut(strings.Join(keys[:min(len(keys), maxKeysNamed)], ", "), maxExcerptRunes)
}

func ask(ctx context.Context, call Caller, pc Piece) answer {
	res, err := call.Call(ctx, pc.Tool, pc.Args)
	if err != nil {
		var blip TransientError
		if errors.As(err, &blip) {
			return answer{problem: cut(blip.Message, 200), transient: true}
		}
		var coded *stacksdk.Error
		if errors.As(err, &coded) {
			return answer{problem: cut(coded.Message, 200)}
		}
		return answer{problem: "the tool could not be called"}
	}
	if res.IsError {
		return answer{problem: "the tool answered with an error: " + cut(oneLine(res.Text), 200)}
	}
	return answer{body: decode(res.Text)}
}

// decode reads a tool's text as JSON when it is JSON, else keeps the text. A JSON answer wrapped in one text block (as MCP servers send
// it) is the same answer.
func decode(text string) any {
	trimmed := strings.TrimSpace(text)
	var v any
	if json.Unmarshal([]byte(trimmed), &v) == nil {
		return v
	}
	return text
}

func draw(pc Piece, a answer) PieceView {
	v := PieceView{Kind: pc.Kind, Title: pc.Title, Unit: pc.Unit}
	if a.problem != "" {
		v.Problem, v.lost = a.problem, a.transient
		return v
	}
	got, ok := get(pc.Path, a.body)
	if !ok {
		v.Problem, v.gap = "the answer has nothing at "+quotePath(pc.Path), true
		return v
	}
	if pc.Time != "" {
		if at, ok := get(pc.Time, a.body); ok {
			v.At = cut(display(at), 40)
		}
	}
	if what := composite(pc.Kind, got); what != "" {
		v.Problem = "the answer at " + quotePath(pc.Path) + " is " + what + ", and a " + string(pc.Kind) + " shows one value: point the path at one value, or use a list or a table"
		return v
	}
	if got, v.Note, v.Problem = ranked(pc, got); v.Problem != "" {
		return v
	}
	drawKind(&v, pc, a, got)
	return v
}

func quotePath(p string) string {
	if p == "" {
		return "the top"
	}
	return "\"" + cut(p, 80) + "\""
}

func get(path string, body any) (any, bool) {
	p, err := pick.Parse(path)
	if err != nil {
		return nil, false
	}
	return p.Get(body)
}

// composite names what a number, status or text cannot show as one value: a list (any of the three) or an object (number and status). It
// is a problem, not a reading, so a draft that points at the wrong place fails its check instead of drawing JSON on the card.
func composite(kind Kind, got any) string {
	switch got.(type) {
	case []any:
		if kind == KindStatus || kind == KindText { // a number over a list is how many it has
			return "a list"
		}
	case map[string]any:
		if kind == KindNumber || kind == KindStatus {
			return "an object"
		}
	}
	return ""
}

// drawKind fills the view for the piece's kind from the value found at its path.
func drawKind(v *PieceView, pc Piece, a answer, got any) {
	switch pc.Kind {
	case KindNumber:
		if pc.Total != "" {
			drawTotal(v, got, pc, answerUnits(a.body))
			return
		}
		drawNumber(v, got, numberUnit(pc, a.body))
	case KindStatus:
		drawStatus(v, got, pc.Good)
	case KindText:
		v.Value = cut(display(got), maxTextRunes)
	case KindList:
		drawList(v, got, pc)
	case KindTable:
		drawTable(v, got, pc, answerUnits(a.body))
	case KindChart:
		drawChart(v, got, pc)
	case KindImage:
		drawImage(v, got)
	}
}

func drawNumber(v *PieceView, got any, unit string) {
	if list, isList := got.([]any); isList { // a number over a list is its count: "how many films" points at the titles
		n := float64(len(list))
		v.Number = &n
		return
	}
	if n, ok := number(got); ok {
		if text, known := units.Format(n, unit); known {
			v.Value, v.Unit, v.Raw = text, "", &n
			return
		}
		v.Number = &n
		return
	}
	v.Value = cut(display(got), maxValueRunes)
}

// drawStatus is good when the value is one of the good values (any case), or, with none named, when it is true, "on", "ok" or a non-zero number.
func drawStatus(v *PieceView, got any, good []string) {
	text := display(got)
	v.Value = cut(text, maxValueRunes)
	ok := false
	if len(good) > 0 {
		for _, g := range good {
			if strings.EqualFold(strings.TrimSpace(g), text) {
				ok = true
			}
		}
	} else {
		switch t := got.(type) {
		case bool:
			ok = t
		case float64:
			ok = t != 0
		case string:
			ok = slicesContainsFold([]string{"on", "ok", "true", "up", "online", "open", "yes", "success"}, t)
		}
	}
	v.OK = &ok
}

func slicesContainsFold(list []string, s string) bool {
	for _, x := range list {
		if strings.EqualFold(x, strings.TrimSpace(s)) {
			return true
		}
	}
	return false
}

func items(got any) ([]any, bool) {
	list, ok := got.([]any)
	return list, ok
}

func drawList(v *PieceView, got any, pc Piece) {
	list, ok := items(got)
	if !ok {
		v.Problem = "the answer at " + quotePath(pc.Path) + " is not a list"
		return
	}
	for i, it := range list {
		if i >= MaxItems {
			v.More = len(list) - MaxItems
			break
		}
		label, _ := get(pc.Label, it)
		item := Item{Label: cut(display(label), maxValueRunes)}
		if pc.Value != "" {
			val, _ := get(pc.Value, it)
			item.Value = cut(cell(val, pc.Unit), maxValueRunes)
		}
		v.Items = append(v.Items, item)
	}
}

func drawTable(v *PieceView, got any, pc Piece, answered map[string]string) {
	list, ok := items(got)
	if !ok {
		v.Problem = "the answer at " + quotePath(pc.Path) + " is not a list"
		return
	}
	unitOf := make([]string, len(pc.Columns))
	for j, c := range pc.Columns {
		unitOf[j] = c.Unit
		if u, ok := answered[c.Path]; ok {
			unitOf[j] = u // the source's own unit wins over what a draft wrote: a draft cannot know what the service sends
		}
		h := c.Label
		if unitOf[j] != "" && !units.Known(unitOf[j]) { // a time or a size is written in each cell, so its heading needs no unit
			h += " (" + unitOf[j] + ")"
		}
		v.Columns = append(v.Columns, h)
	}
	numeric := false
	keys := make([][]*float64, 0, len(list))
	for i, it := range list {
		if i >= MaxTableRows {
			v.More = len(list) - MaxTableRows
			break
		}
		row := make([]string, 0, len(pc.Columns))
		key := make([]*float64, len(pc.Columns))
		for j, c := range pc.Columns {
			got, _ := get(c.Path, it)
			row = append(row, cut(cell(got, unitOf[j]), maxCellRunes))
			if n, ok := got.(float64); ok { // the card sorts a number by its value, not by its text (45s before 1h 29m)
				key[j], numeric = &n, true
			}
		}
		v.Rows = append(v.Rows, row)
		keys = append(keys, key)
	}
	if numeric {
		v.Keys = keys
	}
}

// cell is a value as text: a number in a duration or a size unit as a person reads it (1h 29m, 4.7 GB), anything else as it is.
func cell(v any, unit string) string {
	if n, ok := v.(float64); ok {
		if text, known := units.Format(n, unit); known {
			return text
		}
	}
	return display(v)
}

// numberUnit is the unit a number piece shows its value in: the one the answer gives beside the value (a source's reading is {label, value,
// unit}) or else the one the piece names.
func numberUnit(pc Piece, body any) string {
	if base, ok := strings.CutSuffix(pc.Path, ".value"); ok {
		if u, ok := get(base+".unit", body); ok {
			if s, ok := u.(string); ok && s != "" {
				return s
			}
		}
	}
	return pc.Unit
}

// answerUnits is the unit of each column of a source's rows: the answer lists them by the row's key.
func answerUnits(body any) map[string]string {
	m, ok := body.(map[string]any)
	if !ok {
		return nil
	}
	raw, ok := m["units"].(map[string]any)
	if !ok {
		return nil
	}
	out := make(map[string]string, len(raw))
	for k, u := range raw {
		if s, ok := u.(string); ok {
			out[k] = s
		}
	}
	return out
}

func drawChart(v *PieceView, got any, pc Piece) {
	list, ok := items(got)
	if !ok {
		v.Problem = "the answer at " + quotePath(pc.Path) + " is not a list"
		return
	}
	for i, it := range list {
		y, _ := get(pc.Value, it)
		n, ok := number(y)
		if !ok {
			continue
		}
		var x any = i
		if pc.X != "" {
			if got, ok := get(pc.X, it); ok {
				x = plainX(got)
			}
		}
		v.Points = append(v.Points, Point{X: x, Y: n})
	}
	if len(v.Points) > MaxPoints {
		v.More = len(v.Points) - MaxPoints
		v.Points = v.Points[len(v.Points)-MaxPoints:]
	}
	if len(v.Points) == 0 {
		v.Problem = "no point has a number at " + quotePath(pc.Value)
	}
}

// plainX keeps a number or a short string as the x of a point; anything else becomes its text.
func plainX(x any) any {
	switch t := x.(type) {
	case float64:
		return t
	case string:
		return cut(t, 60)
	}
	return cut(display(x), 60)
}

// number reads a number, or a string that holds one.
func number(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case string:
		var n float64
		if _, err := fmt.Sscan(strings.TrimSpace(t), &n); err == nil {
			return n, true
		}
	}
	return 0, false
}

// display is a value as plain text: a string as it is, a number without trailing zeros, a list or an object as compact JSON.
func display(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		if t {
			return "true"
		}
		return "false"
	case float64:
		return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.6f", t), "0"), ".")
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// cut keeps at most n characters, cleaned of control characters; a cut text ends with an ellipsis.
func cut(s string, n int) string {
	s = stacksdk.CleanText(s, len(s))
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:max(n-1, 0)]) + "…"
}

// MaxImageBytes is the most a picture piece carries (decoded). It is kept in memory with the panel's last reading and sent to the page on every look, and an HTTP source answers at most 1 MiB of text (base64 is a third bigger than the picture), so a bigger limit could never be reached.
const MaxImageBytes = 768 << 10

// drawImage shows a picture a tool answered with: base64 text, or a data address. What is shown is decided by the bytes, never by the type the answer
// declared, and only png, jpeg, gif and webp pass: an svg can carry script, and a web address is never fetched (nothing here can reach the network).
func drawImage(v *PieceView, got any) {
	text, ok := got.(string)
	if !ok {
		v.Problem = "the answer is not a picture: point the path at base64 text or a data address"
		return
	}
	if rest, found := strings.CutPrefix(text, "data:"); found {
		if at := strings.Index(rest, ";base64,"); at >= 0 {
			text = rest[at+len(";base64,"):]
		}
	}
	if base64.StdEncoding.DecodedLen(len(text)) > MaxImageBytes+3 {
		v.Problem = "the picture is too big to keep (at most 768 KB)"
		return
	}
	raw, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(text), ""))
	if err != nil || len(raw) == 0 {
		v.Problem = "the answer is not a picture: it is not base64 text"
		return
	}
	if len(raw) > MaxImageBytes {
		v.Problem = "the picture is too big to keep (at most 768 KB)"
		return
	}
	mime := rasterType(raw)
	if mime == "" {
		v.Problem = "the answer is not a picture the card can show (png, jpeg, gif or webp)"
		return
	}
	v.Image = "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(raw)
}

// rasterType names a picture by its first bytes; empty for anything else (svg included).
func rasterType(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case bytes.HasPrefix(b, []byte{0xff, 0xd8, 0xff}):
		return "image/jpeg"
	case bytes.HasPrefix(b, []byte("GIF87a")), bytes.HasPrefix(b, []byte("GIF89a")):
		return "image/gif"
	case len(b) >= 12 && bytes.HasPrefix(b, []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WEBP")):
		return "image/webp"
	}
	return ""
}

// Described is the piece as a model may read it: a picture becomes one short line (its type and size), never its bytes, which would fill a small model's
// context. Everything else is unchanged. Use it wherever a view is put in a tool's answer or a prompt; the page gets the piece as it is.
func (pv PieceView) Described() PieceView {
	if pv.Image == "" {
		return pv
	}
	kind := "picture"
	if rest, ok := strings.CutPrefix(pv.Image, "data:"); ok {
		if mime, _, found := strings.Cut(rest, ";"); found {
			kind = mime
		}
	}
	pv.Image = fmt.Sprintf("[%s, about %d KB; the picture itself is not shown to you]", kind, len(pv.Image)*3/4/1024)
	return pv
}
