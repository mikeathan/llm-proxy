package models

// Dashboard is the owner's dashboard: the boards (tabs) and the cards on each, with the size of every card. It holds no
// data from any stack, only which cards are placed where and how large. An empty list of boards means "the shipped
// defaults": the screen then builds Home and the stack boards itself, and nothing is stored until the owner changes one.
type Dashboard struct {
	Boards []DashboardBoard `json:"boards"`
	// Introduced are the shipped boards that were put on this saved layout once because they are newer than it (the Lab, ADR-0188). One that is named here
	// and is not on the layout was removed by the owner. A save that leaves it out keeps what was stored.
	Introduced []string `json:"introduced,omitempty"`
}

// DashboardBoard is one tab of the dashboard.
type DashboardBoard struct {
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Cards []DashboardCard `json:"cards"`
	// Sections group the cards into named sections of columns (a board is sections of columns of cards). Cards stay one flat list in
	// order; a card's Section and Column say where it sits, and its order in the list is its order in its column. A board without
	// sections is stored as it always was; the screen reads it as one section.
	Sections []DashboardSection `json:"sections,omitempty"`
	// Spacing is the room between the board's cards: "tight" or "roomy"; empty is normal, so a board saved before it existed reads the same.
	Spacing string `json:"spacing,omitempty"`
	// Grid marks a board whose cards each have their own place and size (X, Cols and H on a grid of twelve; ADR-0169). Its sections are the board's
	// tabs, each stored as one column of twelve so an older version still reads it. Without Grid the board is read as sections of columns.
	Grid bool `json:"grid,omitempty"`
}

// DashboardSection is a titled row of columns. Columns are widths on the grid of twelve (1 to 4 of them, each at least 3, adding to 12).
type DashboardSection struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Columns []int  `json:"columns"`
}

// DashboardCard is one card on a board, in order. Cols is its width in a grid of twelve columns and Rows its height step: 1 Normal, 2 Tall, 3 Extra tall, -1 Compact (capped, it scrolls).
// ID names a card the screen knows; the server does not know which ids exist, so an id it has no card for is skipped on screen.
type DashboardCard struct {
	ID   string `json:"id"`
	Cols int    `json:"cols"`
	Rows int    `json:"rows"`
	// Section and Column place the card on a board that has sections (Column counts from 0); both are empty on a board without.
	Section string `json:"section,omitempty"`
	Column  int    `json:"column,omitempty"`
	// X is the grid column (from 0) the card starts at, and H its height in grid rows; 0 fits the card to its content. Both are used on a Grid board only.
	X int `json:"x,omitempty"`
	H int `json:"h,omitempty"`
	// Narrow is how wide the card is on a phone or a tablet: "half" or "full"; empty follows its width on the grid.
	Narrow string `json:"narrow,omitempty"`
	// Canvas names the workspace file a pinned canvas card (an id starting "canvas-") draws. Any other card has none.
	Canvas *DashboardCanvas `json:"canvas,omitempty"`
}

// DashboardCanvas points at a diagram, SVG or 3D scene the owner pinned from the assistant. The picture itself stays in the
// workspace file (so rewriting the file updates the card); the layout keeps only this reference, which the server bounds.
type DashboardCanvas struct {
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Workspace string `json:"workspace"`
	Path      string `json:"path"`
}
