package scriptsource

import (
	"reflect"
	"testing"
)

func TestLeafNamesListsKeysNeverValues(t *testing.T) {
	p, err := PathsOf(docs(`{"Items":[{"Name":"secret-title","MediaSources":[{"Size":9}]}],"Total":2}`)...)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Items[*].MediaSources[*].Size", "Items[*].Name", "Total"}
	got := LeafNames(p, 10)
	if !reflect.DeepEqual(got, []string{"Items[*].MediaSources[*].Size", "Items[*].Name", "Total"}) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if n := LeafNames(p, 2); len(n) != 2 {
		t.Fatalf("cut at max: %v", n)
	}
}
