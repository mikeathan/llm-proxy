package dashboard

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"llm-proxy/models"
)

// A section is a titled row of columns on the grid of twelve; a card says which section and column it sits in. These bounds keep a board
// drawable: at most MaxSections sections of at most MaxColumns columns, none narrower than MinColumnWidth.
const (
	MaxSections    = 8
	MaxColumns     = 4
	MinColumnWidth = 3
	gridWidth      = 12
)

// normaliseSections trims the names and copies the lists, so the stored layout shares nothing with the request.
func normaliseSections(in []models.DashboardSection) []models.DashboardSection {
	if len(in) == 0 {
		return nil
	}
	out := make([]models.DashboardSection, 0, len(in))
	for _, s := range in {
		s.Name = strings.TrimSpace(s.Name)
		s.Columns = append([]int(nil), s.Columns...)
		out = append(out, s)
	}
	return out
}

// placeUnplaced gives a card that names no section a place: the column with the fewest cards in the board's first section (the first of equals).
// A card written by someone who does not know the board's sections (a canvas pinned from the assistant appends one to Home) then still saves, and
// the screen settles it the same way. A card that names a section or a column is left as it is for validateSections to check.
func placeUnplaced(b *models.DashboardBoard) {
	if len(b.Sections) == 0 || len(b.Sections[0].Columns) == 0 {
		return
	}
	first := b.Sections[0]
	loads := make([]int, len(first.Columns))
	for _, c := range b.Cards {
		if c.Section == first.ID && c.Column >= 0 && c.Column < len(loads) {
			loads[c.Column]++
		}
	}
	for i := range b.Cards {
		c := &b.Cards[i]
		if c.Section != "" || c.Column != 0 {
			continue
		}
		at := 0
		for col, n := range loads {
			if n < loads[at] {
				at = col
			}
		}
		loads[at]++
		c.Section, c.Column = first.ID, at
	}
}

// validateSections checks a board's sections and where each of its cards sits. A board without sections has cards that name none.
func validateSections(b models.DashboardBoard) error {
	columns, err := sectionColumns(b)
	if err != nil {
		return err
	}
	for _, c := range b.Cards {
		if len(b.Sections) == 0 {
			if c.Section != "" || c.Column != 0 {
				return invalid("card %q names a section but board %q has none", c.ID, b.ID)
			}
			continue
		}
		n, known := columns[c.Section]
		if !known {
			return invalid("card %q on board %q is not in one of its sections", c.ID, b.ID)
		}
		if c.Column < 0 || c.Column >= n {
			return invalid("card %q is in column %d of a section that has %d", c.ID, c.Column, n)
		}
	}
	return nil
}

// sectionColumns validates each section and returns how many columns each has, by id.
func sectionColumns(b models.DashboardBoard) (map[string]int, error) {
	if len(b.Sections) > MaxSections {
		return nil, invalid("board %q has more than %d sections", b.ID, MaxSections)
	}
	columns := make(map[string]int, len(b.Sections))
	for _, s := range b.Sections {
		if err := validateID("section", s.ID); err != nil {
			return nil, err
		}
		if _, twice := columns[s.ID]; twice {
			return nil, invalid("section %q appears twice on board %q", s.ID, b.ID)
		}
		if err := validateSection(s); err != nil {
			return nil, err
		}
		columns[s.ID] = len(s.Columns)
	}
	return columns, nil
}

func validateSection(s models.DashboardSection) error {
	if utf8.RuneCountInString(s.Name) > MaxNameLen {
		return invalid("section %q has a name of more than %d characters", s.ID, MaxNameLen)
	}
	for _, r := range s.Name {
		if unicode.IsControl(r) {
			return invalid("section %q has a control character in its name", s.ID)
		}
	}
	if len(s.Columns) < 1 || len(s.Columns) > MaxColumns {
		return invalid("section %q has %d columns; it needs 1 to %d", s.ID, len(s.Columns), MaxColumns)
	}
	sum := 0
	for _, w := range s.Columns {
		if w < MinColumnWidth {
			return invalid("section %q has a column %d wide; the narrowest is %d", s.ID, w, MinColumnWidth)
		}
		sum += w
	}
	if sum != gridWidth {
		return invalid("section %q has columns adding to %d; they must add to %d", s.ID, sum, gridWidth)
	}
	return nil
}
