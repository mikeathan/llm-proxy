package panels

import "testing"

// The answers of a home hub: before, "Status: ok" and a table of names, with no value in either.
func TestCompose_AWrappedNewestReadingIsShown(t *testing.T) {
	for name, c := range map[string]struct{ answer, want string }{
		"one": {`{"status":"ok","data":[{"device":"attic","property":"humidity","values":[{"time":"2026-12-24T00:00:00Z","value":61,"unit":"%"}]}]}`,
			"number Humidity @data[0].values[0].value"},
		"text": {`{"data":[{"device":"rain-sensor","property":"state","values":[{"value":"drizzle"}]}]}`, "text State @data[0].values[0].value"},
		"two values of one": {`{"data":[{"device":"attic","property":"humidity","values":[{"value":61}]},{"device":"attic","property":"temperature","values":[{"value":7.4}]}]}`,
			"number Humidity @data[0].values[0].value\nnumber Temperature @data[1].values[0].value"},
		"one value of two": {`{"data":[{"device":"attic","expose":"humidity","values":[{"value":61}]},{"device":"hall","expose":"humidity","values":[{"value":50}]}]}`,
			"number Attic humidity @data[0].values[0].value\nnumber Hall humidity @data[1].values[0].value"},
		"no name":   {`{"data":[{"values":[{"value":61}]}]}`, "table Values @data[0].values |value"},
		"a history": {`{"data":[{"property":"humidity","values":[{"value":61},{"value":62}]}]}`, "table Data @data |property"},
		"no value":  {`{"data":[{"property":"humidity","values":[{"time":"x"}]}]}`, "table Data @data |property"},
		"two lists": {`{"data":[{"property":"humidity","values":[{"value":1}],"limits":[{"value":2}]}]}`, "table Data @data |property"},
	} {
		if got := outline(Compose(t.Context(), says(c.answer), Recipe{Piece: Piece{Tool: "t"}}).Pieces); got != c.want {
			t.Errorf("%s:\n%s\nwant\n%s", name, got, c.want)
		}
	}
	b := Compose(t.Context(), says(`{"data":[{"property":"humidity","values":[{"time":"2026-12-24T00:00:00Z","value":61}]}]}`), Recipe{Piece: Piece{Tool: "t"}})
	if len(b.Pieces) != 1 || b.Pieces[0].Time != "data[0].values[0].time" {
		t.Errorf("when it was read: %+v", b.Pieces)
	}
}
