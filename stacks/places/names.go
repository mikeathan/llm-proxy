package places

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"llm-proxy-stacks/sdk"
)

// Finding a place by its name goes to Photon, a public search over OpenStreetMap that needs no key (ADR-0178). It is asked once per search the owner or the
// assistant makes, never while somebody types.
const (
	nameHost = "https://photon.komoot.io/api/"
	// tagHost is the same service, asked for everything of a kind around a point.
	tagHost = "https://photon.komoot.io/reverse"
	// maxTagged is how many places of a kind one request gives; coarseSlack makes up for the rounded position that is sent.
	maxTagged     = 50
	coarseSlack   = 100
	maxNameBytes  = 256 << 10
	maxNameQuery  = 120
	maxCandidates = 6
	maxTypeLen    = 40
)

// Found is one place a name search gave.
type Found struct {
	Name string `json:"name"`
	// Where is the town and the country, so two places of one name can be told apart.
	Where string `json:"where,omitempty"`
	Point
	// ID is the place in OpenStreetMap, as Place.ID; Type says what it is.
	ID   string `json:"id,omitempty"`
	Type string `json:"type,omitempty"`
	// value is OpenStreetMap's own word for what it is.
	value string
}

// Label is the name with where it is.
func (f Found) Label() string {
	if f.Where == "" {
		return f.Name
	}
	return f.Name + ", " + f.Where
}

// byName looks a name up. near, when given, puts nearby places first; within also leaves out what is farther than that many metres. Only a position rounded
// to about 100 m is sent.
func (s *Stack) byName(ctx context.Context, name string, near *Point, within float64, limit int) ([]Found, error) {
	name = oneLine(name, maxNameQuery)
	if name == "" {
		return nil, stacksdk.Errorf(stacksdk.CodeInvalid, "say the name of a place, an address or a postcode")
	}
	q := url.Values{"q": {name}, "limit": {strconv.Itoa(limit)}, "lang": {"en"}}
	if near != nil {
		c := near.coarse()
		q.Set("lat", degrees(c.Lat))
		q.Set("lon", degrees(c.Lon))
		if within > 0 {
			south, west, north, east := c.box(within)
			q.Set("bbox", strings.Join([]string{degrees(west), degrees(south), degrees(east), degrees(north)}, ","))
		}
	}
	return s.askNames(ctx, nameHost+"?"+q.Encode(), limit)
}

func (s *Stack) askNames(ctx context.Context, at string, limit int) ([]Found, error) {
	resp, err := s.h.Fetch.Get(ctx, stacksdk.FetchRequest{URL: at, Accept: "application/json", MaxBytes: maxNameBytes})
	if err != nil {
		if code := stacksdk.CodeOf(err); code != stacksdk.CodeInternal && code != stacksdk.CodeTimeout {
			return nil, mapError(err)
		}
		return nil, stacksdk.Errorf(stacksdk.CodeInternal, "the place search could not be reached; try again in a moment")
	}
	return readFound(resp.Body, limit)
}

func degrees(v float64) string { return strconv.FormatFloat(v, 'f', 3, 64) }

func readFound(body []byte, limit int) ([]Found, error) {
	var answer struct {
		Features []struct {
			Properties struct {
				Type     string `json:"osm_type"`
				ID       uint64 `json:"osm_id"`
				Value    string `json:"osm_value"`
				Name     string `json:"name"`
				Number   string `json:"housenumber"`
				Street   string `json:"street"`
				City     string `json:"city"`
				State    string `json:"state"`
				Country  string `json:"country"`
				Postcode string `json:"postcode"`
			} `json:"properties"`
			Geometry struct {
				Coordinates []float64 `json:"coordinates"`
			} `json:"geometry"`
		} `json:"features"`
	}
	if err := json.Unmarshal(body, &answer); err != nil {
		return nil, stacksdk.Errorf(stacksdk.CodeInternal, "the place search gave an answer that could not be read")
	}
	out := []Found{}
	seen := map[string]bool{}
	for _, f := range answer.Features {
		p := f.Properties
		if len(f.Geometry.Coordinates) != 2 || len(out) == limit {
			continue
		}
		found := Found{Point: Point{Lat: f.Geometry.Coordinates[1], Lon: f.Geometry.Coordinates[0]}, Type: poi{Subclass: p.Value}.typeName(), value: p.Value}
		if p.ID > 0 && p.Type != "" {
			found.ID = strings.ToLower(p.Type[:1]) + strconv.FormatUint(p.ID, 10)
		}
		address := strings.TrimSpace(p.Number + " " + p.Street)
		found.Name = oneLine(firstOf(p.Name, address, p.Postcode, p.City), maxNameLen)
		found.Where = oneLine(joined(found.Name, p.City, p.State, p.Country), maxNameLen)
		if found.Name == "" || found.check() != nil || seen[found.Label()] {
			continue
		}
		seen[found.Label()] = true
		out = append(out, found)
	}
	return out, nil
}

func firstOf(list ...string) string {
	for _, s := range list {
		if s != "" {
			return s
		}
	}
	return ""
}

// joined lists the parts that say something new after name.
func joined(name string, parts ...string) string {
	var out []string
	last := name
	for _, p := range parts {
		if p != "" && p != last && p != name {
			out = append(out, p)
			last = p
		}
	}
	return strings.Join(out, ", ")
}

// oneLine is text from outside on a single line, cleaned and cut.
func oneLine(s string, limit int) string {
	return strings.Join(strings.Fields(stacksdk.CleanText(s, limit)), " ")
}

// distanceWords says a distance as a person would.
func distanceWords(meters int) string {
	if meters < 995 { // 995 rounds to a kilometre
		return fmt.Sprintf("%d m", (meters+5)/10*10)
	}
	return fmt.Sprintf("%.1f km", float64(meters)/1000)
}
