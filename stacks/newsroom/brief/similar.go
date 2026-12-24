package brief

import (
	"slices"
	"strings"
)

// The wording rules that let two reports of one story count as one: an outlet under its regional or web spelling, and a headline reworded a little.

// outletSuffixes are the endings that name a regional edition or the web address, not another outlet.
var outletSuffixes = []string{" uk", " us", " usa", " news uk", ".com", ".co.uk"}

// OutletKey reduces an outlet's name to its identity: lower case, without a leading "the" and without a regional or web ending, so "The Guardian",
// "The Guardian UK" and "Guardian.com" are one outlet.
func OutletKey(name string) string {
	k := strings.Join(strings.Fields(strings.ToLower(name)), " ")
	k = strings.TrimPrefix(k, "the ")
	for changed := true; changed; {
		changed = false
		for _, s := range outletSuffixes {
			if t, ok := strings.CutSuffix(k, s); ok && t != "" {
				k, changed = t, true
			}
		}
	}
	return k
}

// stopWords are the words too common in headlines to say two of them are about one story.
var stopWords = map[string]bool{
	"the": true, "and": true, "for": true, "are": true, "was": true, "with": true, "from": true, "that": true, "this": true, "after": true, "amid": true,
	"over": true, "into": true, "his": true, "her": true, "its": true, "has": true, "have": true, "will": true, "says": true, "new": true, "what": true,
}

// headlineWords are the words of a title key that say what the story is about.
func headlineWords(key string) []string {
	var out []string
	for _, w := range strings.Fields(key) {
		if len(w) > 2 && !stopWords[w] && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

// minSharedWords and similarShare say when two headlines are one story reworded: at least this many words in common, and at least this share of the words
// of the two together. Different angles on one event share few words and are left to the model (the prompts ask for one story per event).
const (
	minSharedWords = 4
	similarShare   = 0.6
)

// SimilarKeys says whether two title keys are the same story worded a little differently (an added "- analysis", a changed verb).
func SimilarKeys(a, b string) bool {
	var ix similarIndex
	ix.add(a)
	return len(ix.find(b)) > 0
}

// similarIndex finds the keys that are similar to one, looking only at those that share a word with it: comparing every headline of a full pool with every
// other took many seconds. The zero value is empty.
type similarIndex struct {
	sizes  []int
	byWord map[string][]int
}

// add puts a key in and gives it the next number, from 0.
func (ix *similarIndex) add(key string) {
	if ix.byWord == nil {
		ix.byWord = map[string][]int{}
	}
	words := headlineWords(key)
	for _, w := range words {
		ix.byWord[w] = append(ix.byWord[w], len(ix.sizes))
	}
	ix.sizes = append(ix.sizes, len(words))
}

// find returns the numbers of the keys similar to key, lowest first.
func (ix *similarIndex) find(key string) []int {
	words := headlineWords(key)
	if len(words) < minSharedWords {
		return nil
	}
	shared := map[int]int{}
	for _, w := range words {
		for _, i := range ix.byWord[w] {
			shared[i]++
		}
	}
	var out []int
	for i, n := range shared {
		if union := len(words) + ix.sizes[i] - n; n >= minSharedWords && float64(n)/float64(union) >= similarShare {
			out = append(out, i)
		}
	}
	slices.Sort(out)
	return out
}

// fold adds another report of the same story to a candidate: its reports (once each, up to the bound) and the text a headline-only story lacked.
func (c *candidate) fold(o candidate) {
	c.also = append(c.also, o.item.Key)
	if c.item.Text == "" {
		c.item.Text = o.item.Text
	}
	c.item.Reports = slices.Clone(c.item.Reports)
	for _, r := range o.item.Reports {
		same := func(x Report) bool { return OutletKey(x.Outlet()) == OutletKey(r.Outlet()) && x.Link == r.Link }
		if len(c.item.Reports) < maxReports && !slices.ContainsFunc(c.item.Reports, same) {
			c.item.Reports = append(c.item.Reports, r)
		}
	}
}

// clustered merges candidates that are the same story reworded into the best-ranked one of each. The candidates must already be ranked.
func clustered(ranked []candidate) []candidate {
	var out []candidate
	var ix similarIndex
	for _, c := range ranked {
		if like := ix.find(c.item.Key); len(like) > 0 {
			out[like[0]].fold(c)
			continue
		}
		ix.add(c.item.Key)
		out = append(out, c)
	}
	return out
}
