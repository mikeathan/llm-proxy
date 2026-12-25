package dashboard

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"llm-proxy/models"
)

type memStore struct {
	d        models.Dashboard
	readErr  error
	writeErr error
	deleted  bool
}

func (m *memStore) Read() (models.Dashboard, error) { return m.d, m.readErr }
func (m *memStore) Write(d models.Dashboard) error {
	if m.writeErr != nil {
		return m.writeErr
	}
	m.d = d
	return nil
}
func (m *memStore) Delete() error { m.deleted = true; m.d = models.Dashboard{}; return nil }

func canvasCard(id, kind, path string) models.DashboardCard {
	return models.DashboardCard{ID: id, Cols: 6, Rows: 1, Canvas: &models.DashboardCanvas{Kind: kind, Title: "Plan", Workspace: "assistant", Path: path}}
}

func TestPut_CanvasCards(t *testing.T) {
	okLayout := func(cards ...models.DashboardCard) models.Dashboard {
		return models.Dashboard{Boards: []models.DashboardBoard{board("home", "Home", cards...)}}
	}
	badWS := canvasCard("canvas-a1", "svg", "canvases/a.svg")
	badWS.Canvas.Workspace = "../x"
	cases := []struct {
		name    string
		in      models.Dashboard
		wantErr string
	}{
		{"valid svg", okLayout(canvasCard("canvas-a1", "svg", "canvases/a.svg")), ""},
		{"valid mermaid", okLayout(canvasCard("canvas-a1", "mermaid", "canvases/a.MMD")), ""},
		{"valid scene", okLayout(canvasCard("canvas-a1", "scene", "a.scene.json")), ""},
		{"valid png", okLayout(canvasCard("canvas-a1", "image", "photos/Cam.PNG")), ""},
		{"valid jpeg", okLayout(canvasCard("canvas-a1", "image", "cam.jpeg")), ""},
		{"valid webp", okLayout(canvasCard("canvas-a1", "image", "cam.webp")), ""},
		{"image kind on an svg file", okLayout(canvasCard("canvas-a1", "image", "a.svg")), "must end"},
		{"image kind on a text file", okLayout(canvasCard("canvas-a1", "image", "secrets.yaml")), "must end"},
		{"png file on the svg kind", okLayout(canvasCard("canvas-a1", "svg", "a.png")), "must end"},
		{"unknown kind", okLayout(canvasCard("canvas-a1", "html", "a.html")), "kind"},
		{"kind and suffix disagree", okLayout(canvasCard("canvas-a1", "svg", "secrets.yaml")), "must end"},
		{"traversal", okLayout(canvasCard("canvas-a1", "svg", "../a.svg")), "path"},
		{"absolute", okLayout(canvasCard("canvas-a1", "svg", "/etc/a.svg")), "path"},
		{"unclean", okLayout(canvasCard("canvas-a1", "svg", "a/../b.svg")), "path"},
		{"bad workspace", okLayout(badWS), "workspace"},
		{"canvas on a non-canvas id", okLayout(canvasCard("host-health", "svg", "a.svg")), "canvas"},
		{"canvas id without a canvas", okLayout(card("canvas-a1", 6, 1)), "canvas"},
		{"too many canvases", okLayout(func() []models.DashboardCard {
			var cs []models.DashboardCard
			for i := 0; i <= MaxCanvases; i++ {
				cs = append(cs, canvasCard("canvas-"+string(rune('a'+i)), "svg", "a.svg"))
			}
			return cs
		}()...), "canvas"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := New(&memStore{}).Put(c.in)
			if c.wantErr == "" {
				if err != nil {
					t.Fatalf("Put() error = %v", err)
				}
				return
			}
			if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("Put() error = %v, want ErrInvalid mentioning %q", err, c.wantErr)
			}
		})
	}
}

func card(id string, cols, rows int) models.DashboardCard {
	return models.DashboardCard{ID: id, Cols: cols, Rows: rows}
}

func board(id, name string, cards ...models.DashboardCard) models.DashboardBoard {
	return models.DashboardBoard{ID: id, Name: name, Cards: cards}
}

func TestGet_NothingStoredIsAnEmptyLayoutSoTheScreenUsesItsDefaults(t *testing.T) {
	m := New(&memStore{})
	got, err := m.Get()
	if err != nil || len(got.Boards) != 0 || got.Boards == nil {
		t.Fatalf("Get() = %+v, %v; want an empty, non-nil list of boards and no error", got, err)
	}
}

func TestGet_ReportsAnUnreadableStore(t *testing.T) {
	if _, err := New(&memStore{readErr: errors.New("boom")}).Get(); err == nil {
		t.Fatal("an unreadable store must be an error, not an empty layout that the next save would overwrite")
	}
}

func TestPut_StoresAValidLayoutAndReturnsIt(t *testing.T) {
	st := &memStore{}
	in := models.Dashboard{Boards: []models.DashboardBoard{board("home", "Home", card("host-health", 4, 1), card("radar", 8, 2), card("clock", 4, -1), card("map", 12, 3))}}
	got, err := New(st).Put(in)
	if err != nil {
		t.Fatalf("Put() error = %v", err)
	}
	if len(st.d.Boards) != 1 || st.d.Boards[0].Cards[1].Cols != 8 || len(got.Boards) != 1 {
		t.Fatalf("stored %+v, returned %+v", st.d, got)
	}
}

func TestPut_TrimsTheBoardName(t *testing.T) {
	st := &memStore{}
	if _, err := New(st).Put(models.Dashboard{Boards: []models.DashboardBoard{board("home", "  Home  ")}}); err != nil {
		t.Fatal(err)
	}
	if st.d.Boards[0].Name != "Home" {
		t.Fatalf("name = %q, want trimmed", st.d.Boards[0].Name)
	}
}

func TestPut_RefusesWhatCannotBeADashboard(t *testing.T) {
	many := make([]models.DashboardBoard, MaxBoards+1)
	for i := range many {
		many[i] = board(string(rune('a'+i%26))+strings.Repeat("x", i/26), "B")
	}
	tooManyCards := make([]models.DashboardCard, MaxCards+1)
	for i := range tooManyCards {
		tooManyCards[i] = card(strings.Repeat("c", 1+i), 4, 1)
	}
	cases := map[string]models.Dashboard{
		"too many boards":            {Boards: many},
		"too many cards":             {Boards: []models.DashboardBoard{board("home", "Home", tooManyCards...)}},
		"empty board id":             {Boards: []models.DashboardBoard{board("", "Home")}},
		"board id with a slash":      {Boards: []models.DashboardBoard{board("a/b", "Home")}},
		"board id with capitals":     {Boards: []models.DashboardBoard{board("Home", "Home")}},
		"board id too long":          {Boards: []models.DashboardBoard{board(strings.Repeat("a", MaxIDLen+1), "Home")}},
		"duplicate board id":         {Boards: []models.DashboardBoard{board("home", "A"), board("home", "B")}},
		"empty name":                 {Boards: []models.DashboardBoard{board("home", "   ")}},
		"name too long":              {Boards: []models.DashboardBoard{board("home", strings.Repeat("n", MaxNameLen+1))}},
		"name with a control char":   {Boards: []models.DashboardBoard{board("home", "Ho\nme")}},
		"card id with a space":       {Boards: []models.DashboardBoard{board("home", "Home", card("a b", 4, 1))}},
		"duplicate card on a board":  {Boards: []models.DashboardBoard{board("home", "Home", card("x", 4, 1), card("x", 4, 1))}},
		"too narrow":                 {Boards: []models.DashboardBoard{board("home", "Home", card("x", MinCardWidth-1, 1))}},
		"wider than the grid":        {Boards: []models.DashboardBoard{board("home", "Home", card("x", 13, 1))}},
		"starts before the grid":     {Boards: []models.DashboardBoard{board("home", "Home", gridCard("x", -1, 4, 0, ""))}},
		"runs past the grid":         {Boards: []models.DashboardBoard{board("home", "Home", gridCard("x", 9, 4, 0, ""))}},
		"too low":                    {Boards: []models.DashboardBoard{board("home", "Home", gridCard("x", 0, 4, MinCardHeight-1, ""))}},
		"too high":                   {Boards: []models.DashboardBoard{board("home", "Home", gridCard("x", 0, 4, MaxCardHeight+1, ""))}},
		"phone width not offered":    {Boards: []models.DashboardBoard{board("home", "Home", gridCard("x", 0, 4, 0, "third"))}},
		"width zero":                 {Boards: []models.DashboardBoard{board("home", "Home", card("x", 0, 1))}},
		"height not offered":         {Boards: []models.DashboardBoard{board("home", "Home", card("x", 4, 4))}},
		"height zero (no rows sent)": {Boards: []models.DashboardBoard{board("home", "Home", card("x", 4, 0))}},
		"spacing not offered":        {Boards: []models.DashboardBoard{spaced(board("home", "Home"), "huge")}},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			st := &memStore{}
			_, err := New(st).Put(in)
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("Put() error = %v, want ErrInvalid", err)
			}
			if len(st.d.Boards) != 0 {
				t.Fatalf("a refused layout must not be stored, got %+v", st.d)
			}
		})
	}
}

func gridCard(id string, x, cols, h int, narrow string) models.DashboardCard {
	return models.DashboardCard{ID: id, Cols: cols, Rows: 1, X: x, H: h, Narrow: narrow}
}

func TestPut_KeepsThePlaceAndSizeOfACardOnTheGrid(t *testing.T) {
	st := &memStore{}
	b := board("home", "Home", gridCard("a", 5, 7, 6, "half"), gridCard("b", 0, 5, 0, "full"))
	b.Grid = true
	b.Sections = []models.DashboardSection{{ID: "main", Columns: []int{12}}}
	for i := range b.Cards {
		b.Cards[i].Section = "main"
	}
	if _, err := New(st).Put(models.Dashboard{Boards: []models.DashboardBoard{b}}); err != nil {
		t.Fatalf("Put() error = %v", err)
	}
	if got := st.d.Boards[0]; !reflect.DeepEqual(got, b) {
		t.Fatalf("stored %+v, want %+v", got, b)
	}
}

func spaced(b models.DashboardBoard, spacing string) models.DashboardBoard {
	b.Spacing = spacing
	return b
}

func TestPut_KeepsTheSpacingOfABoard(t *testing.T) {
	st := &memStore{}
	in := models.Dashboard{Boards: []models.DashboardBoard{spaced(board("home", "Home"), "tight"), spaced(board("radio", "Radio"), "roomy"), board("agents", "Agents")}}
	if _, err := New(st).Put(in); err != nil {
		t.Fatalf("Put() error = %v", err)
	}
	if got := []string{st.d.Boards[0].Spacing, st.d.Boards[1].Spacing, st.d.Boards[2].Spacing}; got[0] != "tight" || got[1] != "roomy" || got[2] != "" {
		t.Fatalf("spacing = %q, want tight, roomy and normal (empty)", got)
	}
}

func TestPut_TheSameCardMayBeOnTwoBoards(t *testing.T) {
	in := models.Dashboard{Boards: []models.DashboardBoard{board("home", "Home", card("radar", 4, 1)), board("radio", "Radio", card("radar", 8, 2))}}
	if _, err := New(&memStore{}).Put(in); err != nil {
		t.Fatalf("a card pinned to Home also lives on its stack board: %v", err)
	}
}

func TestPut_AStoreFailureIsNotAnInvalidLayout(t *testing.T) {
	_, err := New(&memStore{writeErr: errors.New("disk full")}).Put(models.Dashboard{})
	if err == nil || errors.Is(err, ErrInvalid) {
		t.Fatalf("Put() error = %v, want a storage error that is not ErrInvalid", err)
	}
}

func TestReset_ForgetsTheLayout(t *testing.T) {
	st := &memStore{d: models.Dashboard{Boards: []models.DashboardBoard{board("home", "Home")}}}
	if err := New(st).Reset(); err != nil || !st.deleted {
		t.Fatalf("Reset() = %v, deleted = %v", err, st.deleted)
	}
}

// A page that knows nothing of introduced boards saves the layout too (a pinned canvas, a drafted board): it must not make a removed board come back.
func TestPut_KeepsTheIntroducedBoardsOfASaveThatLeavesThemOut(t *testing.T) {
	m := New(&memStore{})
	boards := []models.DashboardBoard{{ID: "home", Name: "Home"}}
	if _, err := m.Put(models.Dashboard{Boards: boards, Introduced: []string{"lab"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Put(models.Dashboard{Boards: boards}); err != nil {
		t.Fatal(err)
	}
	if got, err := m.Get(); err != nil || len(got.Introduced) != 1 || got.Introduced[0] != "lab" {
		t.Errorf("introduced = %v, %v", got.Introduced, err)
	}
	if _, err := m.Put(models.Dashboard{Boards: boards, Introduced: []string{"Not An Id"}}); !errors.Is(err, ErrInvalid) {
		t.Errorf("a bad id: %v", err)
	}
}
