package places

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"llm-proxy-stacks/sdk"
)

const (
	towerRecord = `{"osm_type":"way","osm_id":5013364,"lat":"48.8582599","lon":"2.2945006","type":"tower","name":"Tour Eiffel",
 "address":{"house_number":"5","road":"Avenue Anatole France","suburb":"7e","city":"Paris","postcode":"75007","country_code":"fr"},
 "extratags":{"name:en":"Eiffel Tower","opening_hours":"09:30-23:45","website":"https://www.toureiffel.paris/","phone":"+33 1","wheelchair":"limited","fee":"yes","wikidata":"Q243","wikipedia":"fr:Tour Eiffel","check_date":"2026-09-23"}}`
	bistroRecord = `{"osm_type":"node","osm_id":4,"lat":"48.8557","lon":"2.2945","type":"restaurant","name":"Bistro Un","address":{"country_code":"fr"},
 "extratags":{"cuisine":"french;thai","opening_hours":"Mo-Su 18:00-23:00","wheelchair":"no","website":"javascript:alert(1)"}}`
	dinerRecord = `{"osm_type":"node","osm_id":5,"lat":"48.8584","lon":"2.2925","type":"restaurant","name":"Diner Two","address":{"country_code":"fr"},"extratags":{"cuisine":"burger","opening_hours":"Mo-Su 10:00-22:00","wheelchair":"yes"}}`
	jpeg        = "\xff\xd8\xff\xe0 picture"
)

// wiki answers as Wikidata, Wikipedia and Commons do for the tower.
func wiki(at string) string {
	switch {
	case strings.Contains(at, "wbgetentities"):
		return `{"entities":{"Q243":{"sitelinks":{"enwiki":{"title":"Eiffel Tower"}}}}}`
	case strings.Contains(at, "wbgetclaims"):
		return `{"claims":{"P18":[{"mainsnak":{"datavalue":{"value":"Tour Eiffel.jpg"}}}]}}`
	case strings.HasPrefix(at, commonsAPI):
		return `{"query":{"pages":[{"imageinfo":[{"thumburl":"https://thumb.wikimedia.org/a.jpg","extmetadata":{"Artist":{"value":"<a href=\"//x\">Ann &amp; Bo</a>"},"LicenseShortName":{"value":"CC BY-SA 3.0"}}}]}]}}`
	case strings.HasPrefix(at, "https://en.wikipedia.org/api/rest_v1/page/summary/Eiffel_Tower"):
		return `{"type":"standard","extract":"A lattice tower in Paris."}`
	case at == "https://thumb.wikimedia.org/a.jpg":
		return jpeg
	}
	return ""
}

func TestDetails_AWellKnownPlaceHasItsArticleAndACreditedPicture(t *testing.T) {
	r := newDiskRig(t, t.TempDir(), paris...)
	r.net.records, r.net.other = "["+towerRecord+"]", wiki
	var d Details
	if err := r.do(t, "POST", RouteDetails, `{"id":"w5013364"}`, &d); err != nil {
		t.Fatal(err)
	}
	if d.Name != "Eiffel Tower" || d.Address != "5 Avenue Anatole France, 7e, Paris, 75007" || d.Website != "https://www.toureiffel.paris/" || d.Checked != "2026-09-23" {
		t.Errorf("%+v", d)
	}
	if d.Now == nil || !d.Now.Open || d.Now.Until != "23:45" { // 12:00 UTC is 13:00 in Paris
		t.Errorf("hours by the clock of the place: %+v", d.Now)
	}
	if d.About == nil || d.About.Text != "A lattice tower in Paris." || d.About.Page != "https://en.wikipedia.org/wiki/Eiffel_Tower" {
		t.Errorf("%+v", d.About)
	}
	if d.Photo == nil || d.Photo.Credit != "Ann & Bo" || d.Photo.License != "CC BY-SA 3.0" {
		t.Fatalf("%+v", d.Photo)
	}
	resp, err := r.Handle(t.Context(), stacksdk.Request{Method: "GET", Path: "/admin/api/places/photos/" + d.Photo.ID, Params: map[string]string{"photo": d.Photo.ID}})
	if err != nil || resp.ContentType != "image/jpeg" || string(resp.Body) != jpeg {
		t.Errorf("%+v %v", resp, err)
	}
	asked := len(r.net.asked)
	if err := r.do(t, "POST", RouteDetails, `{"id":"w5013364"}`, &d); err != nil || len(r.net.asked) != asked {
		t.Errorf("a place read once is asked for again: %v %v", err, r.net.asked[asked:])
	}
}

func TestDetails_AnOrdinaryPlaceAsksOnlyTheOneService(t *testing.T) {
	r := newRig(t)
	r.net.records = "[" + bistroRecord + "]"
	d, err := r.details(t.Context(), "n4")
	if err != nil || len(r.net.asked) != 1 || !strings.Contains(r.net.asked[0], "osm_ids=N4") {
		t.Fatalf("%v %v", err, r.net.asked)
	}
	if d.Website != "" {
		t.Errorf("a script passes for a website: %q", d.Website)
	}
	if d.Facts[0] != (Fact{"Cuisine", "french, thai"}) || d.Facts[1] != (Fact{"Wheelchair access", "No"}) {
		t.Errorf("%+v", d.Facts)
	}
}

func TestDetails_WithoutTheEncyclopediaTheRestStays(t *testing.T) {
	r := newRig(t)
	r.net.records = "[" + towerRecord + "]"
	d, err := r.details(t.Context(), "w5013364")
	if err != nil || d.Phone == "" || d.Note == "" || d.About != nil {
		t.Errorf("%+v %v", d, err)
	}
}

func TestDetails_RefusesWhatIsNoPlaceAndSaysWhenOneIsGone(t *testing.T) {
	r := newRig(t)
	for _, id := range []string{"", "x1", "n0", "n1,n2", "n1&format=xml", "w-1"} {
		if _, err := r.details(t.Context(), id); stacksdk.CodeOf(err) != stacksdk.CodeInvalid {
			t.Errorf("%q: %v", id, err)
		}
	}
	if _, err := r.details(t.Context(), "n1"); stacksdk.CodeOf(err) != stacksdk.CodeNotFound || len(r.net.asked) != 1 {
		t.Errorf("%v %v", err, r.net.asked)
	}
}

func TestPhoto_ComesOnlyFromTheOneLibraryAndOnlyAsAPicture(t *testing.T) {
	r := newRig(t)
	for _, source := range []string{"https://evil.example/a.jpg", "http://thumb.wikimedia.org/a.jpg", "https://thumb.wikimedia.org.evil.example/a.jpg", "https://x@thumb.wikimedia.org/a.jpg"} {
		if _, err := r.photo(t.Context(), r.offerPhoto(source)); err == nil || len(r.net.asked) != 0 {
			t.Errorf("%s was fetched", source)
		}
	}
	r.net.other = func(string) string { return "<html><script>" }
	if _, err := r.photo(t.Context(), r.offerPhoto("https://thumb.wikimedia.org/a.jpg")); err == nil {
		t.Error("a page passes for a picture")
	}
}

func TestLookup_TheOwnerCanNameAnotherServer(t *testing.T) {
	for set, want := range map[string]string{"": defaultLookupURL, "https://maps.example.org/nominatim/": "https://maps.example.org/nominatim", "http://maps.example.org": defaultLookupURL, "https://a:b@maps.example.org": defaultLookupURL, "https://maps.example.org?x=": defaultLookupURL} {
		r := newRig(t)
		r.conf.set.LookupURL = set
		_, _ = r.records(t.Context(), []string{"n1"})
		if u, err := url.Parse(r.net.asked[0]); err != nil || !strings.HasPrefix(u.String(), want+"/lookup?") {
			t.Errorf("%q: %v", set, r.net.asked)
		}
	}
}

func TestFind_WhatIsNeededIsReadFromTheEntries(t *testing.T) {
	r := newRig(t, paris...)
	r.net.records = "[" + bistroRecord + "," + dinerRecord + "]"
	for _, c := range []struct {
		what  string
		needs []string
		want  string
	}{
		{"food", []string{"open now"}, "Diner Two"}, // 13:00 in Paris: the bistro opens at 18:00
		{"food", []string{"wheelchair"}, "Diner Two"},
		{"food", []string{"thai"}, "Bistro Un"},
		{"thai restaurant", nil, "Bistro Un"},
		{"food", []string{"vegan"}, ""},
		{"food", nil, "Diner Two, Bistro Un"},
	} {
		got, err := r.find(t.Context(), Search{What: c.what, Center: tower, Needs: c.needs})
		if err != nil || names(got) != c.want {
			t.Errorf("%s %v: %q %v", c.what, c.needs, names(got), err)
		}
		if len(c.needs) > 0 && c.needs[0] == "vegan" && (len(got.Notes) != 1 || !strings.Contains(got.Notes[0], "2 of the 2 places checked do not say")) {
			t.Errorf("not saying is not the same as no: %v", got.Notes)
		}
	}
	got, err := r.find(t.Context(), Search{What: "food", Center: tower, Check: true})
	if err != nil || names(got) != "Diner Two, Bistro Un" || !got.Checked || got.Places[0].Now == nil || !got.Places[0].Now.Open || got.Places[1].Cuisine != "french, thai" {
		t.Errorf("%+v %v", got.Places, err)
	}
	if n := r.net.count("/lookup?"); n != 1 {
		t.Errorf("the same places were asked for %d times", n)
	}
}

func TestTool_DetailsOfOneOfTheLastListOrByName(t *testing.T) {
	r := newRig(t, paris...)
	if err := r.do(t, "POST", RouteHere, `{"lat":48.8584,"lon":2.2945}`, nil); err != nil {
		t.Fatal(err)
	}
	r.net.records = "[" + bistroRecord + "," + dinerRecord + "]"
	r.nearby(t, `{"what":"food"}`)
	for _, ask := range []string{"2", "#2", "Bistro Un", "bistro"} {
		got := r.tool(t, ToolDetails, `{"place":"`+ask+`"}`)
		if !strings.HasPrefix(got.Text, "Bistro Un: restaurant.") || got.Map == "" {
			t.Errorf("%s: %+v", ask, got)
		}
		if strings.Contains(got.Text, "48.8") || strings.Contains(got.Text, "2.29") {
			t.Errorf("the model is told a coordinate: %s", got.Text)
		}
	}
	r.net.names = `{"features":[{"properties":{"osm_type":"N","osm_id":5,"osm_value":"restaurant","name":"Diner Two","city":"Paris"},"geometry":{"coordinates":[2.2925,48.8584]}}]}`
	if got := r.tool(t, ToolDetails, `{"place":"Diner Two, Paris"}`); !strings.HasPrefix(got.Text, "Diner Two") || !strings.Contains(got.Text, "open until 22:00") {
		t.Errorf("%s", got.Text)
	}
}

func TestLayers_AnErrorPageIsNoPicture(t *testing.T) {
	webp := "RIFF\x00\x00\x00\x00WEBPVP8 "
	if http.DetectContentType([]byte(webp)) != pictureType {
		t.Fatal("the sample is no picture")
	}
	r := newRig(t)
	r.net.other = func(string) string { return "<html>busy" }
	q := square{layerSatellite, tile{13, 1, 1}}
	if _, err := r.atlas.tile(t.Context(), q); stacksdk.CodeOf(err) != stacksdk.CodeInternal {
		t.Errorf("%v", err)
	}
	r.net.other = func(string) string { return webp }
	if body, err := r.atlas.tile(t.Context(), q); err != nil || string(body) != webp {
		t.Errorf("%v", err)
	}
}

func TestLayers_ADeepTileNobodyHasIsAskedForOnce(t *testing.T) {
	r := newRig(t)
	q := square{layerSatellite, tile{15, 1, 1}}
	for range 3 {
		if _, err := r.atlas.tile(t.Context(), q); stacksdk.CodeOf(err) != stacksdk.CodeNotFound {
			t.Fatalf("%v", err)
		}
	}
	if len(r.net.asked) != 1 {
		t.Errorf("%v", r.net.asked)
	}
	for _, bad := range []square{{layerTerrain, tile{13, 0, 0}}, {layerStreets, tile{15, 0, 0}}, {"roads", tile{1, 0, 0}}} {
		if _, err := r.atlas.tile(t.Context(), bad); stacksdk.CodeOf(err) != stacksdk.CodeInvalid {
			t.Errorf("%+v: %v", bad, err)
		}
	}
}

func TestFind_AWiderLookNamesEachNeedOnce(t *testing.T) {
	r := newRig(t, paris...)
	r.net.records = "[" + bistroRecord + "," + dinerRecord + "]"
	r.net.names = `{"features":[{"properties":{"osm_type":"N","osm_id":4,"osm_value":"restaurant","name":"Bistro Un"},"geometry":{"coordinates":[2.2945,48.8584]}}]}`
	got, err := r.find(t.Context(), Search{What: "zorble restaurant", Center: tower, Needs: []string{"wheelchair"}})
	if err != nil || names(got) != "Diner Two" || len(got.Needs) != 1 || !got.Checked {
		t.Errorf("%q needs %q %v", names(got), got.Needs, err)
	}
}
