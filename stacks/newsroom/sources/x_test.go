package sources

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// xWordsURL is the address an X search for the words "claude code" reads: the owner's words plus the two operators the source adds.
var xWordsURL = NewsSearchURL("site:x.com \"claude code\" when:2d", DefaultNewsLocale)

func TestXQuery_AddsTheSiteAndTheWindowAroundTheWords(t *testing.T) {
	if got := XQuery("claude code"); got != "site:x.com claude code when:2d" {
		t.Errorf("query = %q", got)
	}
	if got := NewsSearchURL(XQuery("a&b"), ""); !strings.Contains(got, "site%3Ax.com+a%26b+when%3A2d") {
		t.Errorf("the words must be encoded, never spliced in: %s", got)
	}
}

func TestXSearch_ReadsPostsWithTheirTextAsTitle(t *testing.T) {
	f := &fakeFetch{bodies: map[string][]byte{xWordsURL: fixture(t, "x-search.rss")}}
	items, err := XSearch{Label: "X: claude code", Words: "\"claude code\"", Fetcher: f}.Fetch(context.Background())
	if err != nil || len(items) == 0 {
		t.Fatalf("items = %d, err = %v", len(items), err)
	}
	for _, it := range items {
		if strings.HasSuffix(it.Title, " - X") || it.Title == "" {
			t.Errorf("the site's own name is not part of a post: %q", it.Title)
		}
		if it.Publisher != "X" || it.Text != "" || it.At.IsZero() || !strings.HasPrefix(it.Link, "https://news.google.com/rss/articles/") {
			t.Errorf("an X post keeps its time and its link and has no snippet: %+v", it)
		}
		if it.Source != "X: claude code" {
			t.Errorf("source = %q", it.Source)
		}
	}
	if len(f.calls) != 1 || f.calls[0] != xWordsURL {
		t.Errorf("one read of the built address, got %v", f.calls)
	}
}

func TestXSearch_ABlockedOrBrokenAnswerIsAFailureNeverNothingNew(t *testing.T) {
	for name, body := range map[string][]byte{
		"consent page": []byte("<html><body>Before you continue to Google</body></html>"),
		"empty body":   []byte(""),
	} {
		f := &fakeFetch{bodies: map[string][]byte{xWordsURL: body}}
		if _, err := (XSearch{Label: "X", Words: "\"claude code\"", Fetcher: f}).Fetch(context.Background()); err == nil {
			t.Errorf("%s: must fail, not read as an empty list", name)
		}
	}
	if _, err := (XSearch{Label: "X", Words: "a", Fetcher: &fakeFetch{err: errors.New("boom")}}).Fetch(context.Background()); err == nil || strings.Count(err.Error(), "X") < 1 {
		t.Errorf("err = %v", err)
	}
}

func TestXSearchSpec_ValidatesTheWordsAndNeedsNoRegion(t *testing.T) {
	ok := Spec{Kind: KindX, Target: "  claude code  ", Instance: "en-GB"}.Canonical()
	if ok.Target != "claude code" || ok.Instance != "" || ok.Validate() != nil {
		t.Errorf("a plain search is valid and keeps no region: %+v, %v", ok, ok.Validate())
	}
	for _, bad := range []string{"", "   ", "site:reuters.com claude", "Claude WHEN:1d", strings.Repeat("a", MaxXWordsRunes+1)} {
		if err := (Spec{Kind: KindX, Target: bad}).Validate(); err == nil {
			t.Errorf("%q must be refused: the source adds site: and when: itself", bad)
		}
	}
	if err := (Spec{Kind: KindX, Target: strings.Repeat("a", MaxXWordsRunes)}).Validate(); err != nil {
		t.Errorf("the longest allowed search must pass: %v", err)
	}
	if got := XQuery(strings.Repeat("a", MaxXWordsRunes)); len([]rune(got)) > MaxQueryRunes {
		t.Errorf("the built query must stay inside the news query bound, got %d", len([]rune(got)))
	}
}

func TestBuild_XSearchGivesTheXReader(t *testing.T) {
	r := Build(Spec{Kind: KindX, Target: "go"}, &fakeFetch{})
	if _, ok := r.(XSearch); !ok {
		t.Fatalf("reader = %T", r)
	}
	if got := (Spec{Kind: KindX, Target: "go"}).Name(); got != "xsearch go" {
		t.Errorf("name = %q", got)
	}
}

func TestLookup_XSearchPreviewsThePosts(t *testing.T) {
	f := &fakeFetch{bodies: map[string][]byte{xWordsURL: fixture(t, "x-search.rss")}}
	p := Lookup(context.Background(), f, "xsearch", "\"claude code\"", "")
	if !p.Found || p.Problem != "" || len(p.Sample) == 0 || !strings.HasPrefix(p.Title, "X: ") {
		t.Fatalf("preview = %+v", p)
	}
	if p := Lookup(context.Background(), f, "xsearch", "site:x.com a", ""); p.Found || p.Problem == "" {
		t.Errorf("an operator is a problem with no request: %+v", p)
	}
}
