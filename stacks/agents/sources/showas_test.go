package sources

import "testing"

func jellyfin() []Source {
	return []Source{{Name: "jellyfin", Reads: []Read{{Name: "movies", Fields: []Field{{Label: "Title", Path: "Items[*].Name"}, {Label: "Runtime", Path: "Items[*].RunTimeTicks"}}}}}}
}

func TestWithShow_SetsUnitAndDivideByName(t *testing.T) {
	orig := jellyfin()
	got, err := WithShow(orig, "jellyfin", "movies", "Runtime", "min-from-ticks")
	if err != nil {
		t.Fatal(err)
	}
	f := got[0].Reads[0].Fields[1]
	if f.Unit != "min" || f.Divide != 600000000 || ShowOf(f) != "min-from-ticks" {
		t.Errorf("field = %+v", f)
	}
	if got[0].Reads[0].Fields[0].Divide != 0 || orig[0].Reads[0].Fields[1].Divide != 0 {
		t.Error("another value, and the list given, are left as they were")
	}
	back, _ := WithShow(got, "jellyfin", "movies", "Runtime", AsIs)
	if g := back[0].Reads[0].Fields[1]; g.Unit != "" || g.Divide != 0 {
		t.Errorf("as it is clears both: %+v", g)
	}
}

func TestWithShow_RefusesWhatIsNotSaved(t *testing.T) {
	for _, c := range [][4]string{{"nope", "movies", "Runtime", "min-from-s"}, {"jellyfin", "nope", "Runtime", "min-from-s"}, {"jellyfin", "movies", "Nope", "min-from-s"}, {"jellyfin", "movies", "Runtime", "furlongs"}} {
		if _, err := WithShow(jellyfin(), c[0], c[1], c[2], c[3]); err == nil {
			t.Errorf("%v should be refused", c)
		}
	}
}

func TestShowOf_NamesACustomDivide(t *testing.T) {
	if got := ShowOf(Field{Unit: "min", Divide: 7}); got != "custom" {
		t.Errorf("got %q", got)
	}
}
