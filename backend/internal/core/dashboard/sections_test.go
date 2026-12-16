package dashboard

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"llm-proxy/models"
)

func section(id, name string, cols ...int) models.DashboardSection {
	return models.DashboardSection{ID: id, Name: name, Columns: cols}
}

func placed(c models.DashboardCard, sectionID string, column int) models.DashboardCard {
	c.Section, c.Column = sectionID, column
	return c
}

func withSections(b models.DashboardBoard, s ...models.DashboardSection) models.DashboardBoard {
	b.Sections = s
	return b
}

func TestPut_KeepsSectionsAndWhereEachCardSits(t *testing.T) {
	st := &memStore{}
	b := withSections(
		board("home", "Home", placed(card("garden", 6, 1), "house", 0), placed(card("fuel", 6, 1), "out", 1)),
		section("house", "Home & garden", 6, 6), section("out", "", 4, 8),
	)
	got, err := New(st).Put(models.Dashboard{Boards: []models.DashboardBoard{b}})
	if err != nil {
		t.Fatalf("Put() error = %v", err)
	}
	if !reflect.DeepEqual(got.Boards[0].Sections, b.Sections) || got.Boards[0].Cards[1].Section != "out" || got.Boards[0].Cards[1].Column != 1 {
		t.Fatalf("stored %+v", got.Boards[0])
	}
}

func TestPut_ALayoutWithoutSectionsStaysAsItWas(t *testing.T) {
	got, err := New(&memStore{}).Put(models.Dashboard{Boards: []models.DashboardBoard{board("home", "Home", card("a", 4, 1))}})
	if err != nil || len(got.Boards[0].Sections) != 0 || got.Boards[0].Cards[0].Section != "" {
		t.Fatalf("got %+v, err %v", got, err)
	}
}

func TestPut_RefusesASectionThatCannotBeDrawn(t *testing.T) {
	ok := section("a", "A", 6, 6)
	many := make([]models.DashboardSection, MaxSections+1)
	for i := range many {
		many[i] = section(strings.Repeat("s", i+1), "S", 12)
	}
	cases := map[string]models.DashboardBoard{
		"too many sections":                           withSections(board("home", "Home"), many...),
		"duplicate section id":                        withSections(board("home", "Home"), ok, section("a", "B", 12)),
		"bad section id":                              withSections(board("home", "Home"), section("A b", "A", 12)),
		"name too long":                               withSections(board("home", "Home"), section("a", strings.Repeat("n", MaxNameLen+1), 12)),
		"name with a control char":                    withSections(board("home", "Home"), section("a", "A\nB", 12)),
		"no columns":                                  withSections(board("home", "Home"), section("a", "A")),
		"five columns":                                withSections(board("home", "Home"), section("a", "A", 3, 3, 2, 2, 2)),
		"a column under three":                        withSections(board("home", "Home"), section("a", "A", 2, 10)),
		"widths not adding to 12":                     withSections(board("home", "Home"), section("a", "A", 6, 4)),
		"card in a section not there":                 withSections(board("home", "Home", placed(card("x", 4, 1), "gone", 0)), ok),
		"card in a column not there":                  withSections(board("home", "Home", placed(card("x", 4, 1), "a", 2)), ok),
		"card with a negative column":                 withSections(board("home", "Home", placed(card("x", 4, 1), "a", -1)), ok),
		"card names a section but the board has none": board("home", "Home", placed(card("x", 4, 1), "a", 0)),
		"card with a column but no section":           withSections(board("home", "Home", placed(card("x", 4, 1), "", 1)), ok),
	}
	for name, b := range cases {
		t.Run(name, func(t *testing.T) {
			st := &memStore{}
			_, err := New(st).Put(models.Dashboard{Boards: []models.DashboardBoard{b}})
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("Put() error = %v, want ErrInvalid", err)
			}
			if len(st.d.Boards) != 0 {
				t.Fatalf("a refused layout must not be stored")
			}
		})
	}
}

func TestPut_TrimsASectionNameAndLetsItBeEmpty(t *testing.T) {
	st := &memStore{}
	b := withSections(board("home", "Home"), section("a", "  Garden  ", 12), section("b", "   ", 12))
	if _, err := New(st).Put(models.Dashboard{Boards: []models.DashboardBoard{b}}); err != nil {
		t.Fatal(err)
	}
	if st.d.Boards[0].Sections[0].Name != "Garden" || st.d.Boards[0].Sections[1].Name != "" {
		t.Fatalf("names = %q, %q", st.d.Boards[0].Sections[0].Name, st.d.Boards[0].Sections[1].Name)
	}
}

// A card appended by another writer (a canvas pinned from the assistant) has no place; the server gives it one rather than refusing the whole layout.
func TestPut_PlacesACardThatArrivesWithoutAPlace(t *testing.T) {
	st := &memStore{}
	b := withSections(
		board("home", "Home", placed(card("a", 6, 1), "main", 0), placed(card("b", 6, 1), "main", 0), placed(card("c", 6, 1), "main", 1), card("pinned", 4, 1), card("second", 4, 1)),
		section("main", "", 6, 6), section("later", "", 12),
	)
	got, err := New(st).Put(models.Dashboard{Boards: []models.DashboardBoard{b}})
	if err != nil {
		t.Fatalf("Put() error = %v", err)
	}
	cards := got.Boards[0].Cards
	// The shortest column of the first section: column 1 has one card, column 0 has two; then the two are level and the first column wins.
	if cards[3].Section != "main" || cards[3].Column != 1 || cards[4].Section != "main" || cards[4].Column != 0 {
		t.Fatalf("placed %+v and %+v", cards[3], cards[4])
	}
	if cards[0].Column != 0 || cards[2].Column != 1 {
		t.Fatalf("a card that had a place moved: %+v", cards)
	}
}
