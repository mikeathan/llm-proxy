package places

import (
	"slices"
	"strings"
)

// need is something the owner wants of a place besides its kind: that it is open, that a wheelchair gets in. Its answer comes from what OpenStreetMap says of
// the place; many places say nothing, which is not the same as no.
type need struct {
	id, label string
	words     []string
	// answer reads it from the place's tags; hours are asked of the clock instead (needOpen).
	answer func(tags map[string]string) verdict
}

type verdict int

const (
	unsaid verdict = iota
	yes
	no
)

const needOpen = "open"

// tagIs answers from one tag: yes for the values listed, no for any other.
func tagIs(key string, good ...string) func(map[string]string) verdict {
	return func(tags map[string]string) verdict {
		v, ok := tags[key]
		switch {
		case !ok || v == "":
			return unsaid
		case slices.Contains(good, v):
			return yes
		}
		return no
	}
}

var needs = []need{
	{id: needOpen, label: "Open now", words: []string{"open", "open now", "currently open", "still open"}},
	{id: "wheelchair", label: "Wheelchair access", words: []string{"wheelchair", "wheelchair access", "accessible", "step free", "step-free"}, answer: tagIs("wheelchair", "yes", "designated")},
	{id: "outdoor", label: "Outdoor seating", words: []string{"outdoor seating", "outdoor", "outside", "terrace", "beer garden"}, answer: tagIs("outdoor_seating", "yes", "terrace", "garden", "patio", "sidewalk", "pedestrian_zone")},
	{id: "vegetarian", label: "Vegetarian", words: []string{"vegetarian", "veggie"}, answer: tagIs("diet:vegetarian", "yes", "only")},
	{id: "vegan", label: "Vegan", words: []string{"vegan"}, answer: tagIs("diet:vegan", "yes", "only")},
	{id: "gluten_free", label: "Gluten free", words: []string{"gluten free", "gluten-free", "coeliac", "celiac"}, answer: tagIs("diet:gluten_free", "yes", "only")},
	{id: "halal", label: "Halal", words: []string{"halal"}, answer: tagIs("diet:halal", "yes", "only")},
	{id: "kosher", label: "Kosher", words: []string{"kosher"}, answer: tagIs("diet:kosher", "yes", "only")},
	{id: "takeaway", label: "Takeaway", words: []string{"takeaway", "take away", "takeout", "to go"}, answer: tagIs("takeaway", "yes", "only")},
	{id: "wifi", label: "Wi-Fi", words: []string{"wifi", "wi-fi", "internet"}, answer: tagIs("internet_access", "yes", "wlan", "wifi")},
	{id: "free", label: "Free entry", words: []string{"free", "free entry", "no fee"}, answer: tagIs("fee", "no")},
	{id: "dogs", label: "Dogs allowed", words: []string{"dog", "dogs", "dog friendly", "dogs allowed"}, answer: tagIs("dog", "yes", "leashed", "outside")},
	{id: "changing", label: "Baby changing", words: []string{"baby changing", "changing table", "baby"}, answer: tagIs("changing_table", "yes")},
	{id: "toilets", label: "Has toilets", words: []string{"has toilets", "with toilets"}, answer: tagIs("toilets", "yes")},
	{id: "cards", label: "Takes cards", words: []string{"cards", "card payment", "contactless"}, answer: func(tags map[string]string) verdict {
		for _, key := range []string{"payment:cards", "payment:credit_cards", "payment:debit_cards", "payment:contactless"} {
			if v := tagIs(key, "yes", "only")(tags); v != unsaid {
				return v
			}
		}
		return unsaid
	}},
}

const (
	maxNeeds    = 6
	maxNeedText = 40
)

// needsFrom reads what was asked for. Words that are no need of the table are looked for in what the place serves and is called ("thai", "ramen").
func needsFrom(asked []string) (known []need, words []string) {
	for _, a := range asked {
		a = strings.ToLower(oneLine(a, maxNeedText))
		if a == "" || len(known)+len(words) >= maxNeeds {
			continue
		}
		at := slices.IndexFunc(needs, func(n need) bool { return n.id == a || slices.Contains(n.words, a) })
		switch {
		case at < 0:
			words = append(words, a)
		case !slices.ContainsFunc(known, func(n need) bool { return n.id == needs[at].id }):
			known = append(known, needs[at])
		}
	}
	return known, words
}

// offers are the needs a place says it meets, as ids, for the list and the map.
func offers(tags map[string]string) []string {
	var out []string
	for _, n := range needs {
		if n.answer != nil && n.answer(tags) == yes {
			out = append(out, n.id)
		}
	}
	return out
}

// serves says whether a word is in what a place serves, sells or is called. A place that says nothing of the kind is unsaid.
func (r record) serves(word string) verdict {
	said := false
	for _, key := range []string{"cuisine", "description", "description:en", "shop", "sport", "brand", "operator", "product", "craft"} {
		if v := r.Tags[key]; v != "" {
			said = said || key == "cuisine"
			if strings.Contains(strings.ToLower(strings.ReplaceAll(v, "_", " ")), word) {
				return yes
			}
		}
	}
	if strings.Contains(strings.ToLower(r.Name), word) {
		return yes
	}
	if said {
		return no
	}
	return unsaid
}
