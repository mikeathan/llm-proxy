package sources

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"llm-proxy-stacks/sdk"
)

// MaxFeedBody is the most of one feed that is read: some publishers put whole articles in theirs. Only MaxItems of it are kept.
const MaxFeedBody = 4 << 20

// Feed reads an RSS or Atom feed: any site's feed, and a GitHub repository's releases.atom. It remembers the last answer and the server's marks of it
// (ETag, Last-Modified), so a feed that did not change is not sent again and gives the same items. Safe for concurrent use.
type Feed struct {
	Label   string
	URL     string
	Fetcher stacksdk.Fetch

	mu             sync.Mutex
	etag, modified string
	last           []Item
}

// Name implements Source.
func (f *Feed) Name() string { return f.Label }

// Fetch implements Source.
func (f *Feed) Fetch(ctx context.Context) ([]Item, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	resp, err := f.Fetcher.Get(ctx, stacksdk.FetchRequest{URL: f.URL, Accept: feedTypes, MaxBytes: MaxFeedBody, IfNoneMatch: f.etag, IfModifiedSince: f.modified})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", f.Label, err)
	}
	if resp.NotModified {
		return slices.Clone(f.last), nil
	}
	if resp.Truncated {
		return nil, fmt.Errorf("%s: the answer was longer than %d bytes: %w", f.Label, MaxFeedBody, ErrShape)
	}
	items, err := ParseFeed(f.Label, resp.Body)
	if err != nil {
		f.etag, f.modified, f.last = "", "", nil
		return nil, fmt.Errorf("%s: %w", f.Label, err)
	}
	f.etag, f.modified, f.last = resp.ETag, resp.LastModified, slices.Clone(items)
	return items, nil
}

const feedTypes = "application/atom+xml, application/rss+xml, application/rdf+xml, application/xml, text/xml"

// feedDoc is every shape a feed comes in: RSS 2.0 keeps its items in a channel, RSS 1.0 beside it, and Atom calls them entries.
type feedDoc struct {
	XMLName xml.Name
	RSS     []feedItem `xml:"channel>item"`
	RDF     []feedItem `xml:"item"`
	Atom    []feedItem `xml:"entry"`
}

// feedItem is one item as its elements, each with its namespace, so a photo's <media:title> is never taken for the item's own title.
type feedItem struct {
	XMLName xml.Name
	Nodes   []feedNode `xml:",any"`
}

type feedNode struct {
	XMLName xml.Name
	Attrs   []xml.Attr `xml:",any,attr"`
	Text    string     `xml:",chardata"`
	Inner   string     `xml:",innerxml"`
}

func (n feedNode) attr(name string) string {
	for _, a := range n.Attrs {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// own is the item's first element with one of the names, in the item's own namespace, that says something.
func (it feedItem) own(names ...string) string {
	for _, name := range names {
		for _, n := range it.Nodes {
			if n.XMLName.Local == name && n.XMLName.Space == it.XMLName.Space && strings.TrimSpace(n.body()) != "" {
				return n.body()
			}
		}
	}
	return ""
}

// other is the first element with the name in a namespace that is not the item's own (dc:date, content:encoded).
func (it feedItem) other(name string) string {
	for _, n := range it.Nodes {
		if n.XMLName.Local == name && n.XMLName.Space != it.XMLName.Space {
			return n.body()
		}
	}
	return ""
}

// body is an element's text, or its markup when it holds elements instead (Atom's xhtml text).
func (n feedNode) body() string {
	if strings.TrimSpace(n.Text) == "" {
		return n.Inner
	}
	return n.Text
}

// ParseFeed reads feed bytes: RSS 2.0, RSS 1.0 (RDF) or Atom, in UTF-8 or a common single-byte encoding, with the HTML entities publishers leave in.
// Anything that is not one of these documents is ErrShape.
func ParseFeed(source string, body []byte) ([]Item, error) {
	dec := xml.NewDecoder(bytes.NewReader(body))
	dec.Strict, dec.Entity, dec.CharsetReader = false, xml.HTMLEntity, charsetReader
	var doc feedDoc
	if err := dec.Decode(&doc); err != nil {
		if utf8.Valid(body) {
			return nil, ErrShape
		}
		// One broken character makes the decoder refuse the whole document: read it again with such bytes replaced.
		return ParseFeed(source, bytes.ToValidUTF8(body, []byte("\uFFFD")))
	}
	var out []Item
	switch strings.ToLower(doc.XMLName.Local) {
	case "rss":
		out = rssItems(source, doc.RSS)
	case "rdf":
		out = rssItems(source, doc.RDF)
	case "feed":
		out = atomItems(source, doc.Atom)
	default:
		return nil, ErrShape
	}
	return bound(out), nil
}

func rssItems(source string, in []feedItem) []Item {
	var out []Item
	for _, it := range in {
		guid := it.own("guid")
		link := CanonicalLink(it.own("link"))
		if link == "" {
			link = CanonicalLink(guid) // a guid is the item's address unless it says otherwise, and then it is no http address
		}
		if link == "" {
			link = it.atomLink()
		}
		out = append(out, Item{
			Source: source, Key: Line(guid, 200), Title: Line(it.own("title"), MaxTitleRune), Link: link,
			Text: Plain(firstText(it.own("description"), it.other("encoded")), MaxTextRune),
			At:   parseTime(firstText(it.own("pubDate"), it.other("date"), it.other("published"), it.other("updated"))), Publisher: Line(it.own("source"), MaxTitleRune),
		})
	}
	return out
}

func atomItems(source string, in []feedItem) []Item {
	var out []Item
	for _, it := range in {
		out = append(out, Item{
			Source: source, Key: Line(it.own("id"), 200), Title: Line(it.own("title"), MaxTitleRune), Link: it.atomLink(),
			Text: Plain(it.own("summary", "content"), MaxTextRune), At: parseTime(it.own("published", "updated")),
		})
	}
	return out
}

// atomLink is the address of the page an Atom link element points at.
func (it feedItem) atomLink() string {
	for _, n := range it.Nodes {
		if rel := n.attr("rel"); n.XMLName.Local == "link" && (rel == "" || rel == "alternate") {
			if l := CanonicalLink(n.attr("href")); l != "" {
				return l
			}
		}
	}
	return ""
}

func firstText(texts ...string) string {
	for _, t := range texts {
		if strings.TrimSpace(t) != "" {
			return t
		}
	}
	return ""
}

// charsetReader decodes the single-byte encodings feeds still use: Western European and Greek. Anything else is an error, which ParseFeed reports as a
// shape it does not read.
func charsetReader(label string, in io.Reader) (io.Reader, error) {
	var high func(b byte) rune
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "utf-8", "utf8", "us-ascii", "ascii":
		return in, nil
	case "iso-8859-1", "latin1", "iso-8859-15", "windows-1252", "cp1252":
		high = western
	case "iso-8859-7", "windows-1253", "cp1253":
		high = greek
	default:
		return nil, fmt.Errorf("unknown encoding %q", label)
	}
	raw, err := io.ReadAll(in)
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	b.Grow(len(raw) + len(raw)/8)
	for _, c := range raw {
		if c < 0x80 {
			b.WriteByte(c)
		} else {
			b.WriteRune(high(c))
		}
	}
	return strings.NewReader(b.String()), nil
}

// windowsMarks are the characters the Windows encodings put at 0x80 to 0x9F, where the ISO ones have controls no feed uses.
var windowsMarks = [32]rune{'€', ' ', '‚', 'ƒ', '„', '…', '†', '‡', 'ˆ', '‰', 'Š', '‹', 'Œ', ' ', 'Ž', ' ', ' ', '‘', '’', '“', '”', '•', '–', '—', '˜', '™', 'š', '›', 'œ', ' ', 'ž', 'Ÿ'}

func western(b byte) rune {
	if b < 0xA0 {
		return windowsMarks[b-0x80]
	}
	return rune(b)
}

func greek(b byte) rune {
	switch {
	case b == 0xA1:
		return '‘'
	case b == 0xA2, b == 0xB6:
		return 'Ά'
	case b == 0xB5:
		return '΅'
	case b == 0xB7, b == 0xBB, b == 0xBD, b < 0xB4:
		return western(b)
	}
	return rune(b) + 0x2D0 // the Greek letters stand in the order Unicode has them
}
