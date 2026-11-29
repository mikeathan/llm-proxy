package sources

import (
	"context"

	"llm-proxy-stacks/sdk"
)

// The X search reads public posts of X (the site's own name is on every result) through the news search: Google News indexes posts and serves them as
// a keyless feed, so no X account, key or login is involved. What it gives is what Google has indexed, which is a sample, some hours late; a post is
// cut at about 200 characters, with no author, counts or replies, and its link is a Google page that sends the reader on to the post. It is unofficial
// and Google can change or refuse it (ADR-0093).
const (
	xSite = "site:x.com"
	// xWindow is how far back a read asks: two days, so a day of downtime or a skipped check loses no post (the seen ledger removes repeats).
	xWindow = "when:2d"
)

// XQuery is the news query an X search of these words reads. The words come first-hand from the owner and were checked (CheckXWords), so they hold no
// operator of their own.
func XQuery(words string) string { return xSite + " " + words + " " + xWindow }

// XSearch reads the posts matching an owner's words. Each item is a post: the title is its text, the publisher is X, and the time is the one Google
// indexed it at.
type XSearch struct {
	Label   string
	Words   string
	Fetcher stacksdk.Fetch
}

// Name implements Source.
func (x XSearch) Name() string { return x.Label }

// Fetch implements Source. A page that is not a feed (a consent or block page) is a failure from the news reader, never an empty list.
func (x XSearch) Fetch(ctx context.Context) ([]Item, error) {
	return NewsSearch{Label: x.Label, Query: XQuery(x.Words), Locale: DefaultNewsLocale, Fetcher: x.Fetcher}.Fetch(ctx)
}
