package sources

// The built-in list of well-known sources the Briefs topic form offers while the owner types or browses. It is plain data: the form copies the chosen
// entry into the topic ({kind, label, target}), so a topic never depends on this list and a later change here cannot alter what a topic reads.
//
// Every feed address was fetched and parsed as RSS or Atom when it was added (2026-11-22 and 2026-12-24). A region's
// weather warnings are picked by the owner and never guessed from where they live. Publishers that have no public feed are searches
// (Reuters and the Associated Press stopped offering RSS), which the topic form keeps with its other searches.

// Categories are the groups of the built-in list, in the order the form shows them.
var Categories = []string{"News", "Technology", "AI", "Business and finance", "Science and health", "Sport", "Greece", "Weather warnings (UK)", "Search a publisher"}

// Entry is one well-known source: what the owner sees (Label, Category) and what a topic reads (Kind and Target).
type Entry struct {
	Label    string `json:"label"`
	Category string `json:"category"`
	Kind     Kind   `json:"kind"`
	Target   string `json:"target"`
}

// Spec is the source a topic keeps when the owner picks the entry.
func (e Entry) Spec() Spec { return Spec{Kind: e.Kind, Label: e.Label, Target: e.Target} }

// Catalog returns the built-in list, a fresh copy.
func Catalog() []Entry {
	out := make([]Entry, len(catalog))
	copy(out, catalog)
	return out
}

var catalog = []Entry{
	{"BBC News", "News", KindFeed, "https://feeds.bbci.co.uk/news/rss.xml"},
	{"BBC World", "News", KindFeed, "https://feeds.bbci.co.uk/news/world/rss.xml"},
	{"BBC UK", "News", KindFeed, "https://feeds.bbci.co.uk/news/uk/rss.xml"},
	{"The Guardian World", "News", KindFeed, "https://www.theguardian.com/world/rss"},
	{"The Guardian UK", "News", KindFeed, "https://www.theguardian.com/uk/rss"},
	{"Al Jazeera", "News", KindFeed, "https://www.aljazeera.com/xml/rss/all.xml"},
	{"NPR News", "News", KindFeed, "https://feeds.npr.org/1001/rss.xml"},
	{"Deutsche Welle", "News", KindFeed, "https://rss.dw.com/rdf/rss-en-all"},
	{"France 24", "News", KindFeed, "https://www.france24.com/en/rss"},
	{"Sky News", "News", KindFeed, "https://feeds.skynews.com/feeds/rss/world.xml"},
	{"ABC News Australia", "News", KindFeed, "https://www.abc.net.au/news/feed/51120/rss.xml"},
	{"CBC News", "News", KindFeed, "https://www.cbc.ca/webfeed/rss/rss-topstories"},
	{"The Independent World", "News", KindFeed, "https://www.independent.co.uk/news/world/rss"},
	{"The Verge", "Technology", KindFeed, "https://www.theverge.com/rss/index.xml"},
	{"Ars Technica", "Technology", KindFeed, "https://feeds.arstechnica.com/arstechnica/index"},
	{"TechCrunch", "Technology", KindFeed, "https://techcrunch.com/feed/"},
	{"Wired", "Technology", KindFeed, "https://www.wired.com/feed/rss"},
	{"Hacker News front page", "Technology", KindFeed, "https://news.ycombinator.com/rss"},
	{"Engadget", "Technology", KindFeed, "https://www.engadget.com/rss.xml"},
	{"BBC Technology", "Technology", KindFeed, "https://feeds.bbci.co.uk/news/technology/rss.xml"},
	{"MIT Technology Review", "Technology", KindFeed, "https://www.technologyreview.com/feed/"},
	{"The Register", "Technology", KindFeed, "https://www.theregister.com/headlines.atom"},
	{"Krebs on Security", "Technology", KindFeed, "https://krebsonsecurity.com/feed/"},
	{"The Hacker News", "Technology", KindFeed, "https://feeds.feedburner.com/TheHackersNews"},
	{"Techmeme", "Technology", KindFeed, "https://www.techmeme.com/feed.xml"},
	{"Tom's Hardware", "Technology", KindFeed, "https://www.tomshardware.com/feeds/all"},
	{"OpenAI news", "AI", KindFeed, "https://openai.com/news/rss.xml"},
	{"Google DeepMind", "AI", KindFeed, "https://deepmind.google/blog/rss.xml"},
	{"Google AI", "AI", KindFeed, "https://blog.google/technology/ai/rss/"},
	{"Hugging Face", "AI", KindFeed, "https://huggingface.co/blog/feed.xml"},
	{"llama.cpp releases", "AI", KindFeed, "https://github.com/ggml-org/llama.cpp/releases.atom"},
	{"The Decoder", "AI", KindFeed, "https://the-decoder.com/feed/"},
	{"TechCrunch AI", "AI", KindFeed, "https://techcrunch.com/category/artificial-intelligence/feed/"},
	{"BBC Business", "Business and finance", KindFeed, "https://feeds.bbci.co.uk/news/business/rss.xml"},
	{"CNBC Top News", "Business and finance", KindFeed, "https://www.cnbc.com/id/100003114/device/rss/rss.html"},
	{"MarketWatch Top Stories", "Business and finance", KindFeed, "https://feeds.content.dowjones.io/public/rss/mw_topstories"},
	{"Financial Times", "Business and finance", KindFeed, "https://www.ft.com/rss/home"},
	{"Guardian Business", "Business and finance", KindFeed, "https://www.theguardian.com/uk/business/rss"},
	{"Investing.com", "Business and finance", KindFeed, "https://www.investing.com/rss/news.rss"},
	{"CoinDesk", "Business and finance", KindFeed, "https://www.coindesk.com/arc/outboundfeeds/rss/"},
	{"Bank of England news", "Business and finance", KindFeed, "https://www.bankofengland.co.uk/rss/news"},
	{"Federal Reserve press releases", "Business and finance", KindFeed, "https://www.federalreserve.gov/feeds/press_all.xml"},
	{"BBC Science", "Science and health", KindFeed, "https://feeds.bbci.co.uk/news/science_and_environment/rss.xml"},
	{"Nature", "Science and health", KindFeed, "https://www.nature.com/nature.rss"},
	{"NASA", "Science and health", KindFeed, "https://www.nasa.gov/news-release/feed/"},
	{"Science Daily", "Science and health", KindFeed, "https://www.sciencedaily.com/rss/all.xml"},
	{"BBC Health", "Science and health", KindFeed, "https://feeds.bbci.co.uk/news/health/rss.xml"},
	{"WHO news", "Science and health", KindFeed, "https://www.who.int/rss-feeds/news-english.xml"},
	{"BBC Sport", "Sport", KindFeed, "https://feeds.bbci.co.uk/sport/rss.xml"},
	{"ESPN", "Sport", KindFeed, "https://www.espn.com/espn/rss/news"},
	{"The Guardian Greece", "Greece", KindFeed, "https://www.theguardian.com/world/greece/rss"},
	{"in.gr", "Greece", KindFeed, "https://www.in.gr/feed/"},
	{"Naftemporiki", "Greece", KindFeed, "https://www.naftemporiki.gr/feed/"},
	{"Proto Thema", "Greece", KindFeed, "https://www.protothema.gr/rss/"},
	{"Zougla", "Greece", KindFeed, "https://www.zougla.gr/feed/"},
	{"Weather warnings: UK", "Weather warnings (UK)", KindFeed, "https://www.metoffice.gov.uk/public/data/PWSCache/WarningsRSS/Region/UK"},
	{"Weather warnings: Orkney and Shetland", "Weather warnings (UK)", KindFeed, "https://www.metoffice.gov.uk/public/data/PWSCache/WarningsRSS/Region/os"},
	{"Weather warnings: Highlands and Eilean Siar", "Weather warnings (UK)", KindFeed, "https://www.metoffice.gov.uk/public/data/PWSCache/WarningsRSS/Region/he"},
	{"Weather warnings: Grampian", "Weather warnings (UK)", KindFeed, "https://www.metoffice.gov.uk/public/data/PWSCache/WarningsRSS/Region/gr"},
	{"Weather warnings: Strathclyde", "Weather warnings (UK)", KindFeed, "https://www.metoffice.gov.uk/public/data/PWSCache/WarningsRSS/Region/st"},
	{"Weather warnings: Central, Tayside and Fife", "Weather warnings (UK)", KindFeed, "https://www.metoffice.gov.uk/public/data/PWSCache/WarningsRSS/Region/ta"},
	{"Weather warnings: Dumfries, Galloway, Lothian and Borders", "Weather warnings (UK)", KindFeed, "https://www.metoffice.gov.uk/public/data/PWSCache/WarningsRSS/Region/dg"},
	{"Weather warnings: Northern Ireland", "Weather warnings (UK)", KindFeed, "https://www.metoffice.gov.uk/public/data/PWSCache/WarningsRSS/Region/ni"},
	{"Weather warnings: Wales", "Weather warnings (UK)", KindFeed, "https://www.metoffice.gov.uk/public/data/PWSCache/WarningsRSS/Region/wl"},
	{"Weather warnings: North West England", "Weather warnings (UK)", KindFeed, "https://www.metoffice.gov.uk/public/data/PWSCache/WarningsRSS/Region/nw"},
	{"Weather warnings: North East England", "Weather warnings (UK)", KindFeed, "https://www.metoffice.gov.uk/public/data/PWSCache/WarningsRSS/Region/ne"},
	{"Weather warnings: Yorkshire and Humber", "Weather warnings (UK)", KindFeed, "https://www.metoffice.gov.uk/public/data/PWSCache/WarningsRSS/Region/yh"},
	{"Weather warnings: West Midlands", "Weather warnings (UK)", KindFeed, "https://www.metoffice.gov.uk/public/data/PWSCache/WarningsRSS/Region/wm"},
	{"Weather warnings: East Midlands", "Weather warnings (UK)", KindFeed, "https://www.metoffice.gov.uk/public/data/PWSCache/WarningsRSS/Region/em"},
	{"Weather warnings: East of England", "Weather warnings (UK)", KindFeed, "https://www.metoffice.gov.uk/public/data/PWSCache/WarningsRSS/Region/ee"},
	{"Weather warnings: South West England", "Weather warnings (UK)", KindFeed, "https://www.metoffice.gov.uk/public/data/PWSCache/WarningsRSS/Region/sw"},
	{"Weather warnings: London and South East England", "Weather warnings (UK)", KindFeed, "https://www.metoffice.gov.uk/public/data/PWSCache/WarningsRSS/Region/se"},
	{"Reuters", "Search a publisher", KindNews, "site:reuters.com"},
	{"Associated Press", "Search a publisher", KindNews, "site:apnews.com"},
	{"Bloomberg", "Search a publisher", KindNews, "site:bloomberg.com"},
	{"Wall Street Journal", "Search a publisher", KindNews, "site:wsj.com"},
	{"The New York Times", "Search a publisher", KindNews, "site:nytimes.com"},
}
