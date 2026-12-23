package panels

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"llm-proxy-stacks/sdk"
)

type says string

func (s says) Call(context.Context, string, json.RawMessage) (stacksdk.ToolResult, error) {
	return stacksdk.ToolResult{Text: string(s)}, nil
}

func outline(pieces []Piece) string {
	var out []string
	for _, p := range pieces {
		line := string(p.Kind) + " " + p.Title + " @" + p.Path
		for _, c := range p.Columns {
			line += " |" + c.Path
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func TestCompose_BuildsPiecesFromTheAnswersOwnKeys(t *testing.T) {
	for name, c := range map[string]struct {
		answer, want string
		piece        Piece
		show         []string
	}{
		"values and a table": {answer: `{"MovieCount":3,"busy":false,"gone":null,"sessions":[{"user":"a","name":"x","deep":{"n":1}}]}`,
			want: "number Movie count @MovieCount\ntext Busy @busy\ntable Sessions @sessions |name |user"},
		"an MCP server's envelope": {answer: `{"data":[{"values":{"temperature":4.5}}]}`, want: "number Values temperature @data[0].values.temperature"},
		"a source's picked values": {answer: `{"values":[{"label":"Films","value":3},{"label":"State","value":"up"}]}`,
			want: "number Films @values[0].value\ntext State @values[1].value"},
		"one value stays the piece it was": {answer: `42`, piece: Piece{Kind: KindNumber, Title: "Answer"}, want: "number Answer @"},
		"a number over a list counts it":   {answer: `[1,2]`, piece: Piece{Kind: KindNumber, Title: "How many"}, want: "number How many @"},
		"a key no path can write":          {answer: `{"a.b":1,"c":2}`, want: "number C @c"},
		"only the column asked for":        {answer: `{"hours":[{"time":"1","rain":2,"wind":3}]}`, show: []string{"rain"}, want: "table Hours @hours |time |rain"},
	} {
		c.piece.Tool = "t"
		b := Compose(t.Context(), says(c.answer), Recipe{Piece: c.piece, Show: c.show})
		if got := outline(b.Pieces); got != c.want || b.Problem != "" {
			t.Errorf("%s: %s\ngot\n%s\nwant\n%s", name, b.Problem, got, c.want)
		}
	}
}

func TestCompose_IsBoundedAndSaysWhenThereIsNothing(t *testing.T) {
	many := map[string]any{}
	for _, k := range strings.Split("abcdefghijklmnop", "") {
		many[k] = 1
		many["l"+k] = []any{map[string]any{"n": 1}}
	}
	raw, _ := json.Marshal(many)
	b := Compose(t.Context(), says(raw), Recipe{Piece: Piece{Tool: "t"}})
	tables := strings.Count(outline(b.Pieces), "table ")
	if len(b.Pieces) != MaxPieces || tables != maxComposedTables {
		t.Errorf("%d pieces, %d tables", len(b.Pieces), tables)
	}
	for _, empty := range []string{`{}`, `[]`, `{"a":{}}`} {
		if b := Compose(t.Context(), says(empty), Recipe{Piece: Piece{Tool: "t"}}); b.Problem == "" {
			t.Errorf("%s: %+v", empty, b)
		}
	}
}
