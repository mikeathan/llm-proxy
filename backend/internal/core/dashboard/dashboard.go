// Package dashboard keeps the owner's dashboard layout: the boards (tabs), the cards on each and each card's size. It holds
// no stack data. The screen builds its shipped defaults when nothing is stored, so an empty layout is a normal answer.
package dashboard

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"llm-proxy/models"
)

// The limits keep one request, and the file it becomes, small.
const (
	MaxBoards  = 20
	MaxCards   = 40
	MaxIDLen   = 40
	MaxNameLen = 40
	// A card on the grid of twelve: its narrowest width, and its heights in grid rows (0 fits its content).
	MinCardWidth  = 2
	MinCardHeight = 2
	MaxCardHeight = 24
	// A canvas card points at a workspace file (see models.DashboardCanvas); at most this many sit in the layout.
	MaxCanvases   = 8
	MaxCanvasPath = 200
	// CanvasIDPrefix starts the id of a card that holds a canvas.
	CanvasIDPrefix = "canvas-"
)

// ErrInvalid marks a layout the server refuses; the message says which part and why.
var ErrInvalid = errors.New("the dashboard layout is not valid")

// idPattern is a short lower-case word with digits and hyphens: safe to show, store and use as a key.
var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// workspacePattern is the id rule every workspace route applies.
var workspacePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

// allowedRows are the heights of a board without a grid: 1 Normal, 2 Tall,
// 3 Extra tall and -1 Compact. Compact is not 0, so a card sent with no rows at all (which decodes as 0) is still refused, not made compact.
var (
	allowedRows = map[int]bool{-1: true, 1: true, 2: true, 3: true}
	// allowedNarrow is how wide a card is on a phone or tablet; empty follows its width on the grid.
	allowedNarrow = map[string]bool{"": true, "half": true, "full": true}
)

// canvasSuffixes: a canvas card's file must end as its kind says, so a card cannot point a diagram at some other file.
// An "image" card shows a picture file the workspace already holds (a photo, a snapshot a device wrote); svg is its own kind, so it is not here.
var canvasSuffixes = map[string][]string{"svg": {".svg"}, "mermaid": {".mmd", ".mermaid"}, "scene": {".scene.json"}, "image": {".png", ".jpg", ".jpeg", ".webp", ".gif"}}

// ImageSuffixes are the file endings an image card accepts. The raw file route must serve each of them (a test in the handlers keeps the two lists together).
func ImageSuffixes() []string { return append([]string(nil), canvasSuffixes["image"]...) }

// Store keeps the layout. A missing file is an empty layout.
type Store interface {
	Read() (models.Dashboard, error)
	Write(models.Dashboard) error
	Delete() error
}

// Manager reads and replaces the layout.
type Manager struct{ store Store }

func New(store Store) *Manager { return &Manager{store: store} }

// Get returns the layout. Nothing stored is an empty list of boards, never nil.
func (m *Manager) Get() (models.Dashboard, error) {
	d, err := m.store.Read()
	if err != nil {
		return models.Dashboard{Boards: []models.DashboardBoard{}}, fmt.Errorf("failed to read the dashboard layout: %w", err)
	}
	return normalise(d), nil
}

// Put checks the layout and replaces the stored one with it, returning what was stored. A refused layout stores nothing.
func (m *Manager) Put(d models.Dashboard) (models.Dashboard, error) {
	d = normalise(d)
	if err := validate(d); err != nil {
		return models.Dashboard{}, err
	}
	if d.Introduced == nil {
		stored, err := m.store.Read()
		if err != nil {
			return models.Dashboard{}, fmt.Errorf("failed to read the dashboard layout: %w", err)
		}
		d.Introduced = stored.Introduced
	}
	if err := m.store.Write(d); err != nil {
		return models.Dashboard{}, fmt.Errorf("failed to save the dashboard layout: %w", err)
	}
	return d, nil
}

// Reset forgets the layout, so the screen shows its defaults again. A factory reset calls it too.
func (m *Manager) Reset() error { return m.store.Delete() }

// normalise trims names and makes every list non-nil so the JSON always has [] and never null.
func normalise(d models.Dashboard) models.Dashboard {
	out := models.Dashboard{Boards: make([]models.DashboardBoard, 0, len(d.Boards)), Introduced: d.Introduced}
	for _, b := range d.Boards {
		b.Name = strings.TrimSpace(b.Name)
		cards := make([]models.DashboardCard, 0, len(b.Cards))
		b.Cards = append(cards, b.Cards...)
		b.Sections = normaliseSections(b.Sections)
		placeUnplaced(&b)
		out.Boards = append(out.Boards, b)
	}
	return out
}

// allowedSpacing is the room between a board's cards; empty is normal.
var allowedSpacing = map[string]bool{"": true, "tight": true, "roomy": true}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

func validate(d models.Dashboard) error {
	if len(d.Boards) > MaxBoards {
		return invalid("at most %d boards", MaxBoards)
	}
	if err := validateIntroduced(d.Introduced); err != nil {
		return err
	}
	seen := map[string]bool{}
	canvases := 0
	for _, b := range d.Boards {
		if err := validateID("board", b.ID); err != nil {
			return err
		}
		if seen[b.ID] {
			return invalid("board %q appears twice", b.ID)
		}
		seen[b.ID] = true
		if err := validateName(b); err != nil {
			return err
		}
		if err := validateCards(b); err != nil {
			return err
		}
		if err := validateSections(b); err != nil {
			return err
		}
		if !allowedSpacing[b.Spacing] {
			return invalid("board %q has a spacing of %q; the board offers tight, normal (empty) or roomy", b.ID, b.Spacing)
		}
		canvases += countCanvases(b)
	}
	if canvases > MaxCanvases {
		return invalid("at most %d canvas cards", MaxCanvases)
	}
	return nil
}

func validateIntroduced(ids []string) error {
	if len(ids) > MaxBoards {
		return invalid("at most %d introduced boards", MaxBoards)
	}
	for _, id := range ids {
		if err := validateID("board", id); err != nil {
			return err
		}
	}
	return nil
}

func countCanvases(b models.DashboardBoard) int {
	n := 0
	for _, c := range b.Cards {
		if c.Canvas != nil {
			n++
		}
	}
	return n
}

func validateID(what, id string) error {
	if id == "" || utf8.RuneCountInString(id) > MaxIDLen || !idPattern.MatchString(id) {
		return invalid("a %s id is 1 to %d lower-case letters, digits or hyphens, got %q", what, MaxIDLen, id)
	}
	return nil
}

func validateName(b models.DashboardBoard) error {
	n := utf8.RuneCountInString(b.Name)
	if n == 0 || n > MaxNameLen {
		return invalid("board %q needs a name of 1 to %d characters", b.ID, MaxNameLen)
	}
	for _, r := range b.Name {
		if unicode.IsControl(r) {
			return invalid("board %q has a control character in its name", b.ID)
		}
	}
	return nil
}

func validateCards(b models.DashboardBoard) error {
	if len(b.Cards) > MaxCards {
		return invalid("board %q has more than %d cards", b.ID, MaxCards)
	}
	onBoard := map[string]bool{}
	for _, c := range b.Cards {
		if err := validateID("card", c.ID); err != nil {
			return err
		}
		if onBoard[c.ID] {
			return invalid("card %q is twice on board %q", c.ID, b.ID)
		}
		onBoard[c.ID] = true
		if err := validateSize(c); err != nil {
			return err
		}
		if err := validateCanvas(c); err != nil {
			return err
		}
	}
	return nil
}

// validateSize checks a card's width, height and place on the grid of twelve.
func validateSize(c models.DashboardCard) error {
	if c.Cols < MinCardWidth || c.Cols > gridWidth {
		return invalid("card %q has a width of %d columns; it can be %d to %d", c.ID, c.Cols, MinCardWidth, gridWidth)
	}
	if !allowedRows[c.Rows] {
		return invalid("card %q has a height of %d rows; a board offers -1 (compact), 1, 2 or 3", c.ID, c.Rows)
	}
	if c.X < 0 || c.X+c.Cols > gridWidth {
		return invalid("card %q starts at column %d and is %d wide, which does not fit the grid of %d", c.ID, c.X, c.Cols, gridWidth)
	}
	if c.H != 0 && (c.H < MinCardHeight || c.H > MaxCardHeight) {
		return invalid("card %q is %d grid rows high; it can be %d to %d, or 0 to fit its content", c.ID, c.H, MinCardHeight, MaxCardHeight)
	}
	if !allowedNarrow[c.Narrow] {
		return invalid("card %q has a phone width of %q; it can be half, full or empty", c.ID, c.Narrow)
	}
	return nil
}

// validateCanvas checks the reference a canvas card carries: only a "canvas-" card has one, every such card has one, its kind is
// known, and it names a clean workspace-relative path that ends as the kind says. The server never reads the file.
func validateCanvas(c models.DashboardCard) error {
	isCanvasID := strings.HasPrefix(c.ID, CanvasIDPrefix)
	if c.Canvas == nil {
		if isCanvasID {
			return invalid("canvas card %q has no canvas", c.ID)
		}
		return nil
	}
	if !isCanvasID {
		return invalid("card %q carries a canvas but its id does not start with %q", c.ID, CanvasIDPrefix)
	}
	if !workspacePattern.MatchString(c.Canvas.Workspace) {
		return invalid("canvas card %q has an invalid workspace", c.ID)
	}
	if err := validateCanvasPath(c); err != nil {
		return err
	}
	return validateCanvasTitle(c)
}

func validateCanvasPath(c models.DashboardCard) error {
	p := c.Canvas.Path
	suffixes, known := canvasSuffixes[c.Canvas.Kind]
	if !known {
		return invalid("canvas card %q has an unknown kind %q", c.ID, c.Canvas.Kind)
	}
	if len(p) > MaxCanvasPath || p == "" || !filepath.IsLocal(p) || filepath.Clean(p) != p {
		return invalid("canvas card %q has an invalid path", c.ID)
	}
	lower := strings.ToLower(p)
	for _, s := range suffixes {
		if strings.HasSuffix(lower, s) {
			return nil
		}
	}
	return invalid("canvas card %q: the path must end in %s", c.ID, strings.Join(suffixes, " or "))
}

func validateCanvasTitle(c models.DashboardCard) error {
	n := utf8.RuneCountInString(c.Canvas.Title)
	if n == 0 || n > MaxNameLen {
		return invalid("canvas card %q needs a title of 1 to %d characters", c.ID, MaxNameLen)
	}
	for _, r := range c.Canvas.Title {
		if unicode.IsControl(r) {
			return invalid("canvas card %q has a control character in its title", c.ID)
		}
	}
	return nil
}
