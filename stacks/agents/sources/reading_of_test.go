package sources

import (
	"encoding/json"
	"testing"
	"time"
)

func TestReadingOf_PicksTheFieldsOfAnAnswerInHandAndKnowsWhatIsDry(t *testing.T) {
	var body any
	if err := json.Unmarshal([]byte(`{"items":[{"name":"a","size":5},{"name":"b","size":9}]}`), &body); err != nil {
		t.Fatal(err)
	}
	rd := Read{Name: "sizes", Fields: []Field{{Label: "Name", Path: "items[*].name"}, {Label: "Size", Path: "items[*].size", Unit: "MB"}}}
	got := ReadingOf("files", rd, body, time.Unix(1, 0))
	if got.Source != "files" || got.Read != "sizes" || len(got.Values) != 2 || got.Body == nil {
		t.Fatalf("%+v", got)
	}
	if dry := got.Dry(rd); len(dry) != 0 {
		t.Fatalf("both fields are filled: %+v", dry)
	}
	rd.Fields = append(rd.Fields, Field{Label: "Owner", Path: "items[*].owner"})
	if dry := ReadingOf("files", rd, body, time.Unix(1, 0)).Dry(rd); len(dry) != 1 || dry[0].Label != "Owner" {
		t.Fatalf("a field the answer lacks is dry: %+v", dry)
	}
}
