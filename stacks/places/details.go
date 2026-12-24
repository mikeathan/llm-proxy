package places

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"sync"
	"time"

	"llm-proxy-stacks/sdk"
)

// Fact is one thing known about a place, in words.
type Fact struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Details is what is known of one place.
type Details struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
	Point
	Address string `json:"address,omitempty"`
	Phone   string `json:"phone,omitempty"`
	Website string `json:"website,omitempty"`
	Menu    string `json:"menu,omitempty"`
	// Hours are the opening hours as they are published; Now is what they say of this moment, nil when that is not certain.
	Hours string   `json:"hours,omitempty"`
	Now   *OpenNow `json:"now,omitempty"`
	Facts []Fact   `json:"facts,omitempty"`
	About *Article `json:"about,omitempty"`
	Photo *Photo   `json:"photo,omitempty"`
	// Checked is the day somebody last confirmed the entry, when they said so.
	Checked string `json:"checked,omitempty"`
	// Note says what could not be read.
	Note string `json:"note,omitempty"`
}

const (
	detailsTimeout = 20 * time.Second
	aboutTimeout   = 8 * time.Second
	maxURLLen      = 500
)

// factLabels are the facts shown, in this order: the tag, and what it is called. Everything else a place says of itself is left out.
var factLabels = []struct{ tag, label string }{
	{"cuisine", "Cuisine"}, {"wheelchair", "Wheelchair access"}, {"wheelchair:description", "Access"}, {"fee", "Entry fee"}, {"charge", "Price"},
	{"outdoor_seating", "Outdoor seating"}, {"takeaway", "Takeaway"}, {"delivery", "Delivery"}, {"reservation", "Booking"}, {"diet:vegetarian", "Vegetarian"}, {"diet:vegan", "Vegan"},
	{"diet:gluten_free", "Gluten free"}, {"diet:halal", "Halal"}, {"diet:kosher", "Kosher"}, {"internet_access", "Internet"}, {"dog", "Dogs"}, {"toilets", "Toilets"},
	{"changing_table", "Baby changing"}, {"payment:cards", "Cards"}, {"payment:contactless", "Contactless"}, {"payment:cash", "Cash"}, {"smoking", "Smoking"},
	{"stars", "Stars"}, {"rooms", "Rooms"}, {"capacity", "Capacity"}, {"socket:type2", "Type 2 sockets"}, {"socket:type2_combo", "CCS sockets"}, {"brand", "Brand"}, {"operator", "Run by"},
	{"religion", "Religion"}, {"denomination", "Denomination"}, {"artist_name", "Artist"}, {"architect", "Architect"}, {"start_date", "Dates from"}, {"height", "Height (m)"},
	{"ele", "Altitude (m)"}, {"listed_status", "Listed"}, {"historic:period", "Period"}, {"inscription", "Inscription"}, {"surface", "Surface"}, {"lit", "Lit at night"},
	{"level", "Floor"}, {"description:en", "Description"}, {"description", "Description"},
}

// factsOf turns tags into facts. "fee: no" and the like are said as words.
func factsOf(tags map[string]string) []Fact {
	var out []Fact
	described := false
	for _, f := range factLabels {
		v := tags[f.tag]
		if v == "" || (f.label == "Description" && described) {
			continue
		}
		described = described || f.label == "Description"
		out = append(out, Fact{Label: f.label, Value: factValue(v)})
	}
	return out
}

var plainValues = map[string]string{"yes": "Yes", "no": "No", "limited": "Limited", "only": "Only", "designated": "Yes", "wlan": "Wi-Fi", "customers": "For customers", "leashed": "On a lead"}

func factValue(v string) string {
	if plain, ok := plainValues[v]; ok {
		return plain
	}
	return strings.ReplaceAll(strings.ReplaceAll(v, ";", ", "), "_", " ")
}

// webAddress is an address the owner may open: http or https, and nothing that hides where it goes.
func webAddress(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), ";")
	if s != "" && !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || !strings.Contains(u.Host, ".") || len(s) > maxURLLen {
		return ""
	}
	return u.String()
}

// detailsOf words a record.
func (s *Stack) detailsOf(r record) Details {
	t := r.Tags
	return Details{
		ID: r.ID, Name: firstOf(t["name:en"], r.Name, r.Kind), Type: r.Kind, Point: r.At, Address: r.Address,
		Phone: firstOf(t["phone"], t["contact:phone"], t["contact:mobile"]), Website: webAddress(firstOf(t["website"], t["contact:website"], t["url"])),
		Menu: webAddress(firstOf(t["website:menu"], t["menu:url"])), Hours: t["opening_hours"], Now: s.openNow(r), Facts: factsOf(t), Checked: firstOf(t["check_date:opening_hours"], t["check_date"]),
	}
}

// openNow says whether a place is open, or nil when its hours or its clock are not known for certain.
func (s *Stack) openNow(r record) *OpenNow {
	hours, ok := parseHours(r.Tags["opening_hours"])
	if !ok {
		return nil
	}
	var own *Point
	if o := s.ownPlace(s.store.read()); o != nil {
		own = &o.Point
	}
	zone := zoneOf(r.Country, r.At, own)
	if zone == nil {
		return nil
	}
	now := hours.at(s.now().In(zone))
	return &now
}

const msgUnknownPlace = "OpenStreetMap has no entry for this place any more"

// details reads one place: its entry, and for a well-known one its article and picture.
func (s *Stack) details(ctx context.Context, id string) (Details, error) {
	if !osmIDForm.MatchString(id) {
		return Details{}, stacksdk.Errorf(stacksdk.CodeInvalid, "that is not a place on the map")
	}
	ctx, cancel := context.WithTimeout(ctx, detailsTimeout)
	defer cancel()
	found, err := s.records(ctx, []string{id})
	if err != nil {
		return Details{}, err
	}
	r, ok := found[id]
	if !ok {
		return Details{}, stacksdk.Errorf(stacksdk.CodeNotFound, msgUnknownPlace)
	}
	d := s.detailsOf(r)
	story, err := s.storyOf(ctx, r)
	if err != nil {
		d.Note = "The article and the picture could not be read just now."
	}
	d.About = story.About
	if story.Photo != nil {
		p := *story.Photo
		p.ID = s.offerPhoto(p.Source)
		d.Photo = &p
	}
	return d, nil
}

// story is what Wikipedia and Wikimedia Commons have about a place.
type story struct {
	About *Article `json:"about,omitempty"`
	Photo *Photo   `json:"photo,omitempty"`
}

// storyOf reads the article and the picture of a place that has them, side by side, and keeps both. A part that fails leaves the other.
func (s *Stack) storyOf(ctx context.Context, r record) (st story, err error) {
	item, article := r.Tags["wikidata"], r.Tags["wikipedia"]
	if item == "" && article == "" {
		return st, nil
	}
	key := "story:" + r.ID
	if s.shelf != nil {
		if body, ok := s.shelf.detail(ctx, key); ok && json.Unmarshal(body, &st) == nil {
			return st, nil
		}
	}
	ctx, cancel := context.WithTimeout(ctx, aboutTimeout)
	defer cancel()
	var aboutErr, photoErr error
	var wg sync.WaitGroup
	wg.Go(func() { st.About, aboutErr = s.readAbout(ctx, item, article) })
	wg.Go(func() { st.Photo, photoErr = s.readPhoto(ctx, item) })
	wg.Wait()
	if aboutErr != nil {
		return st, aboutErr
	}
	if photoErr != nil {
		return st, photoErr
	}
	if body, err := json.Marshal(st); err == nil && s.shelf != nil {
		_ = s.shelf.putDetail(ctx, key, body) // read again next time when the disk refuses it
	}
	return st, nil
}
