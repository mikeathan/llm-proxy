package places

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"llm-proxy-stacks/sdk"
)

func (r rig) stateNow(t *testing.T) stateView {
	t.Helper()
	var v stateView
	if err := r.do(t, "GET", RouteState, "", &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestQuick_TheRowIsTheOwners(t *testing.T) {
	r := newRig(t)
	if got := r.stateNow(t).Quick; len(got) != len(firstQuick) || got[0].Label != "Interesting" {
		t.Fatalf("%+v", got)
	}
	if err := r.do(t, "PUT", RouteQuick, `{"quick":[{"what":"tyres","label":"mine"},{"what":" Parcelforce\n"},{"what":"parcelforce"},{"what":""},{"what":"amazon locker","label":"Amazon"}]}`, nil); err != nil {
		t.Fatal(err)
	}
	want := []Quick{{"tyres", "Tyres"}, {"Parcelforce", "Parcelforce"}, {"amazon locker", "Amazon"}}
	if got := r.stateNow(t).Quick; !slices.Equal(got, want) {
		t.Errorf("%+v", got)
	}
	if again, err := openStore(r.dir); err != nil || !slices.Equal(again.read().quick(), want) {
		t.Errorf("not kept: %v", err)
	}
	var many []Quick
	for i := range maxQuick + 1 {
		many = append(many, Quick{What: fmt.Sprint("x", i)})
	}
	body, _ := json.Marshal(map[string]any{"quick": many})
	if err := r.do(t, "PUT", RouteQuick, string(body), nil); stacksdk.CodeOf(err) != stacksdk.CodeInvalid {
		t.Errorf("%v", err)
	}
	if err := r.do(t, "PUT", RouteQuick, `{"quick":[]}`, nil); err != nil || len(r.stateNow(t).Quick) != len(firstQuick) {
		t.Errorf("an empty row goes back to the first one: %v", err)
	}
}

func TestKinds_EachIsWhole(t *testing.T) {
	seen := map[string]bool{}
	for _, k := range kinds {
		if k.id == "" || k.label == "" || k.group == "" || len(k.match)+len(k.tags) == 0 || seen[k.id] {
			t.Errorf("%+v", k)
		}
		seen[k.id] = true
	}
	for _, id := range firstQuick {
		if !seen[id] {
			t.Errorf("the first row names %q", id)
		}
	}
}

func TestKinds_WhatPeopleCallThem(t *testing.T) {
	for what, want := range map[string]string{"parking": "parking", "car tyres garage": "tyres", "tyres": "tyres", "Post boxes": "postbox", "post drop boxes": "postbox", "garage": "garage", "parcel lockers": "lockers", "amazon drop boxes": "lockers amazon", "Amazon lockers": "lockers amazon", "Parcelforce": " parcelforce", "Parcel Force": " parcelforce", "sorting office": "depot"} {
		k, rest, exact := kindFor(what)
		got := k.id
		if !exact {
			got += " " + rest
		}
		if got != want {
			t.Errorf("%q: %q, want %q", what, got, want)
		}
	}
}

func TestFind_WhatTheMapLeavesOutIsAskedForByItsTag(t *testing.T) {
	r := newRig(t, paris...)
	r.net.names = `{"features":[{"properties":{"osm_type":"N","osm_id":9,"osm_value":"tyres","name":"Pneus"},"geometry":{"coordinates":[2.2960,48.8590]}},
	 {"properties":{"osm_type":"N","osm_id":10,"osm_value":"tyres","name":"Too far"},"geometry":{"coordinates":[2.40,48.8590]}}]}`
	got, err := r.find(t.Context(), Search{What: "tyres", Center: tower})
	if err != nil || names(got) != "Pneus" || got.Places[0].Type != "tyre shop" || got.Places[0].ID != "n9" {
		t.Fatalf("%+v %v", got, err)
	}
	if len(r.net.asked) != 1 || !strings.Contains(r.net.asked[0], "/reverse?") || !strings.Contains(r.net.asked[0], "osm_tag=shop%3Atyres") || !strings.Contains(r.net.asked[0], "lat=48.858&") {
		t.Errorf("%v", r.net.asked)
	}
}

func TestFame_AMuseumComesBeforeAUniversityKnownInAFewMoreLanguages(t *testing.T) {
	museum, university := poi{Class: "museum", Languages: 12}, poi{Class: "college", Subclass: "university", Languages: 40}
	if fame(museum) <= fame(university) {
		t.Errorf("museum %.1f, university %.1f", fame(museum), fame(university))
	}
	interesting, _ := kindByID(kindInteresting)
	if interesting.has(poi{Name: "Books", Class: "library", Subclass: "books", Languages: 9}) {
		t.Error("a bookshop is no sight")
	}
}
