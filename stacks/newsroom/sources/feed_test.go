package sources

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"llm-proxy-stacks/sdk"
)

const rdfFeed = `<?xml version="1.0" encoding="UTF-8"?>
<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#" xmlns="http://purl.org/rss/1.0/" xmlns:dc="http://purl.org/dc/elements/1.1/">
<channel rdf:about="https://x.example"><title>Channel</title></channel>
<item rdf:about="https://x.example/1"><title>First</title><link>https://x.example/1</link><description>Text one</description><dc:date>2026-12-23</dc:date></item>
<item rdf:about="https://x.example/2"><title>Second</title><link>https://x.example/2</link><dc:date>2026-12-24T09:30:00Z</dc:date></item>
</rdf:RDF>`

func TestParseFeed_ReadsRSS1WithItsItemsBesideTheChannel(t *testing.T) {
	items, err := ParseFeed("x", []byte(rdfFeed))
	if err != nil || len(items) != 2 {
		t.Fatalf("items = %+v, err = %v", items, err)
	}
	if items[0].Title != "First" || items[0].Text != "Text one" || !items[0].At.Equal(time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("first = %+v", items[0])
	}
	if !items[1].At.Equal(time.Date(2026, 12, 24, 9, 30, 0, 0, time.UTC)) {
		t.Errorf("second = %+v", items[1])
	}
}

func rss(item string) string {
	return `<rss version="2.0" xmlns:media="http://search.yahoo.com/mrss/" xmlns:atom="http://www.w3.org/2005/Atom" xmlns:content="http://purl.org/rss/1.0/modules/content/"><channel><title>C</title>` + item + `</channel></rss>`
}

func TestParseFeed_TakesTheItemsOwnElementsAndToleratesWhatPublishersWrite(t *testing.T) {
	for name, c := range map[string]struct {
		body              string
		title, link, text string
	}{
		"a photo's title does not replace the headline": {rss(`<item><title>Headline</title><link>https://x.example/a</link><media:content><media:title>Photo</media:title></media:content><media:title>Photo</media:title></item>`), "Headline", "https://x.example/a", ""},
		"an empty atom link does not empty the link":    {rss(`<item><title>H</title><link>https://x.example/a</link><atom:link rel="self"/></item>`), "H", "https://x.example/a", ""},
		"HTML entities":     {rss(`<item><title>Caf&eacute; &ndash; now</title><link>https://x.example/a</link></item>`), "Café – now", "https://x.example/a", ""},
		"text in content":   {rss(`<item><title>H</title><link>https://x.example/a</link><content:encoded><![CDATA[<p>Whole text</p>]]></content:encoded></item>`), "H", "https://x.example/a", "Whole text"},
		"the guid as link":  {rss(`<item><title>H</title><guid>https://x.example/g</guid></item>`), "H", "https://x.example/g", ""},
		"windows encoding":  {`<?xml version="1.0" encoding="windows-1252"?>` + rss("<item><title>It\x92s \xa35</title><link>https://x.example/a</link></item>"), "It’s £5", "https://x.example/a", ""},
		"Greek encoding":    {`<?xml version="1.0" encoding="iso-8859-7"?>` + rss("<item><title>\xc1\xe8\xde\xed\xe1</title><link>https://x.example/a</link></item>"), "Αθήνα", "https://x.example/a", ""},
		"one broken letter": {rss("<item><title>Bad \xff byte</title><link>https://x.example/a</link></item>"), "Bad \uFFFD byte", "https://x.example/a", ""},
	} {
		items, err := ParseFeed("x", []byte(c.body))
		if err != nil || len(items) != 1 {
			t.Errorf("%s: items = %+v, err = %v", name, items, err)
			continue
		}
		if got := items[0]; got.Title != c.title || got.Link != c.link || got.Text != c.text {
			t.Errorf("%s: got %q %q %q", name, got.Title, got.Link, got.Text)
		}
	}
	if _, err := ParseFeed("x", []byte(`<?xml version="1.0" encoding="klingon"?>`+rss(""))); !errors.Is(err, ErrShape) {
		t.Errorf("an unknown encoding is a shape this reader does not know: %v", err)
	}
}

func TestParseTime_ReadsTheLayoutsFeedsUse(t *testing.T) {
	want := time.Date(2026, 12, 24, 16, 3, 0, 0, time.UTC)
	for _, s := range []string{
		"2026-12-24T16:03:00Z", "2026-12-24T18:03:00+02:00", "2026-12-24T16:03:00.000Z", "2026-12-24 16:03:00", "2026-12-24T18:03:00+0200",
		"Thu, 24 Dec 2026 16:03:00 GMT", "Thu, 24 Dec 2026 16:03:00 Z", "Thu, 24 Dec 2026 16:03 GMT", "24 Dec 2026 16:03:00 +0000", "Thu, 24 Dec 2026 11:03:00 EST",
		"Thursday, 24 December 2026 16:03:00 +0000", " Thu,  24 Dec 2026 16:03:00 UTC ",
	} {
		if got := parseTime(s); !got.Equal(want) {
			t.Errorf("parseTime(%q) = %v", s, got)
		}
	}
	if got := parseTime("2026-12-24"); !got.Equal(want.Truncate(24 * time.Hour)) {
		t.Errorf("a date alone = %v", got)
	}
	for _, s := range []string{"", "yesterday", "24/12/2026"} {
		if !parseTime(s).IsZero() {
			t.Errorf("parseTime(%q) must be unknown", s)
		}
	}
}

// markedFetch answers as a server that knows its marks: 304 while the request carries the current one.
type markedFetch struct {
	body, etag string
	sent       []stacksdk.FetchRequest
}

func (m *markedFetch) Get(_ context.Context, req stacksdk.FetchRequest) (stacksdk.FetchResponse, error) {
	m.sent = append(m.sent, req)
	if m.etag != "" && req.IfNoneMatch == m.etag {
		return stacksdk.FetchResponse{NotModified: true}, nil
	}
	return stacksdk.FetchResponse{Body: []byte(m.body), ETag: m.etag}, nil
}

func TestFeed_AsksOnlyForWhatChangedAndKeepsItsLastItems(t *testing.T) {
	srv := &markedFetch{body: rss(`<item><title>One</title><link>https://x.example/1</link></item>`), etag: `"a"`}
	f := &Feed{Label: "x", URL: "https://x.example/feed", Fetcher: srv}
	first, err := f.Fetch(context.Background())
	if err != nil || len(first) != 1 {
		t.Fatalf("first = %+v, %v", first, err)
	}
	first[0].Title = "changed by a caller"
	again, err := f.Fetch(context.Background())
	if err != nil || len(again) != 1 || again[0].Title != "One" {
		t.Fatalf("an unchanged feed gives the same items: %+v, %v", again, err)
	}
	srv.body, srv.etag = rss(`<item><title>Two</title><link>https://x.example/2</link></item>`), `"b"`
	if got, err := f.Fetch(context.Background()); err != nil || got[0].Title != "Two" || srv.sent[2].IfNoneMatch != `"a"` {
		t.Fatalf("a changed feed is read again: %+v, %v", got, err)
	}
	// A page that is no feed must not leave a mark that hides the feed when it comes back.
	srv.body, srv.etag = "<html></html>", `"c"`
	if _, err := f.Fetch(context.Background()); !errors.Is(err, ErrShape) {
		t.Fatalf("err = %v", err)
	}
	if _, err := f.Fetch(context.Background()); !errors.Is(err, ErrShape) || srv.sent[4].IfNoneMatch != "" {
		t.Errorf("a broken answer must not be remembered: %v, %+v", err, srv.sent[4])
	}
}

func TestNewsSearch_AsksForTheLastDayAndThenTheLastWeek(t *testing.T) {
	day, week := NewsSearchURL("quiet subject when:1d", "en-GB"), NewsSearchURL("quiet subject when:7d", "en-GB")
	f := &fakeFetch{bodies: map[string][]byte{day: []byte(rss("")), week: fixture(t, "news-search.rss")}}
	items, err := NewsSearch{Label: "n", Query: "quiet subject", Locale: "en-GB", Fetcher: f}.Fetch(context.Background())
	if err != nil || len(items) != 3 || strings.Join(f.calls, " ") != day+" "+week {
		t.Fatalf("items = %d, err = %v, calls = %v", len(items), err, f.calls)
	}
	f = &fakeFetch{bodies: map[string][]byte{day: fixture(t, "news-search.rss")}}
	if _, err := (NewsSearch{Label: "n", Query: "quiet subject", Locale: "en-GB", Fetcher: f}).Fetch(context.Background()); err != nil || len(f.calls) != 1 {
		t.Errorf("a day with news is one request: %v, %v", err, f.calls)
	}
}
