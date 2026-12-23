package panels

import (
	"encoding/json"
	"testing"
	"time"
)

// Whatever an answer holds, a ranked piece is drawn or says why not: it never panics, never loses or invents a row, and its view can always be written.
func FuzzRank(f *testing.F) {
	for _, body := range []string{twoLists, `[]`, `[null]`, `[[1],[2]]`, `[1,"2",null,{"value":3}]`, `{"values":[{"label":"a","value":[1,2],"unit":"GB"}]}`, `[{"v":1e308},{"v":1e308}]`, `[{"":1}]`, `{"rows":[{"value":1,"unit":7}]}`} {
		f.Add(body, "-v", "value", 2)
		f.Add(body, "", "", 0)
	}
	f.Fuzz(func(t *testing.T, body, sort, value string, top int) {
		if !json.Valid([]byte(body)) {
			return
		}
		pieces := []Piece{{Kind: KindList, Sort: sort, Top: top}, {Kind: KindTable, Columns: []Column{{Label: "a", Path: value}}, Sort: sort, Top: top}, {Kind: KindChart, Value: value, Sort: sort, Top: top}}
		for _, total := range Totals {
			pieces = append(pieces, Piece{Kind: KindNumber, Value: value, Total: total, Sort: sort, Top: top})
			for _, show := range [][]string{nil, {value}} {
				pieces = append(pieces, Compose(t.Context(), says(body), Recipe{Piece: Piece{Tool: tool}, Sort: sort, Top: top, Total: total, Show: show}).Pieces...)
			}
		}
		for _, pc := range pieces {
			FillPath(t.Context(), says(body), pc)
			FillColumns(t.Context(), says(body), pc)
			FillKind(t.Context(), says(body), pc)
			DropRank(t.Context(), says(body), pc)
			FillRank(t.Context(), says(body), pc)
			FillChart(t.Context(), says(body), pc)
			pc.Title, pc.Tool = "x", tool
			if pc.validate(offered) != nil {
				continue
			}
			v := Resolve(t.Context(), Panel{Pieces: []Piece{pc}}, says(body), time.Now()).Pieces[0]
			if _, err := json.Marshal(v); err != nil {
				t.Fatalf("%+v: %v", pc, err)
			}
			rows, isList := items(decode(body))
			if n := len(v.Rows) + v.More; pc.Kind == KindTable && pc.Path == "" && isList && v.Problem == "" {
				want := len(rows)
				if pc.Top > 0 {
					want = min(want, pc.Top)
				}
				if n != want {
					t.Fatalf("%d rows of %d shown: %+v", n, want, pc)
				}
			}
		}
	})
}
