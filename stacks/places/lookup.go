package places

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"llm-proxy-stacks/sdk"
)

// What OpenStreetMap says of a place comes from Nominatim, by the place's own number (ADR-0180). Its usage policy
// (https://operations.osmfoundation.org/policies/nominatim/) is kept here: only when the owner or their assistant asks, never more than one request a second,
// what was read is kept, and the owner can name another server in the settings (places: place_lookup_url) without a new version of this program.
const (
	defaultLookupURL = "https://nominatim.openstreetmap.org"
	lookupEvery      = 1100 * time.Millisecond
	lookupBatch      = 40
	maxLookupBytes   = 1 << 20
	maxTagLen        = 300
	maxTags          = 200
)

// record is a place as OpenStreetMap has it.
type record struct {
	ID      string            `json:"id"`
	Name    string            `json:"name,omitempty"`
	Kind    string            `json:"kind,omitempty"`
	At      Point             `json:"at"`
	Address string            `json:"address,omitempty"`
	Country string            `json:"country,omitempty"`
	Tags    map[string]string `json:"tags,omitempty"`
}

var osmIDForm = regexp.MustCompile(`^[nwr][1-9][0-9]{0,18}$`)

// spacer lets one request through at a time, and the next one only after a pause. down is what is said when the wait was too long.
type spacer struct {
	every time.Duration
	down  string
	mu    sync.Mutex
	next  time.Time
}

func (s *spacer) wait(ctx context.Context) error {
	s.mu.Lock()
	now := time.Now()
	at := s.next
	if at.Before(now) {
		at = now
	}
	s.next = at.Add(s.every)
	s.mu.Unlock()
	pause := time.NewTimer(at.Sub(now))
	defer pause.Stop()
	select {
	case <-pause.C:
		return nil
	case <-ctx.Done():
		return stacksdk.Errorf(stacksdk.CodeTimeout, s.down)
	}
}

const msgLookupDown = "the service that knows about places could not be reached; try again in a moment"

// records gives what is known of the places with these ids, from what is kept and then from the service. A place it does not know is left out. When only a
// part could be read, that part comes with the error.
func (s *Stack) records(ctx context.Context, ids []string) (map[string]record, error) {
	out := map[string]record{}
	var missing []string
	for _, id := range ids {
		if _, seen := out[id]; seen || !osmIDForm.MatchString(id) {
			continue
		}
		if r, ok := s.keptRecord(ctx, id); ok {
			out[id] = r
		} else {
			missing = append(missing, id)
		}
	}
	for len(missing) > 0 {
		n := min(len(missing), lookupBatch)
		found, err := s.askRecords(ctx, missing[:n])
		if err != nil {
			return out, err
		}
		for _, r := range found {
			out[r.ID] = r
			s.keepRecord(ctx, r)
		}
		missing = missing[n:]
	}
	return out, nil
}

func (s *Stack) keptRecord(ctx context.Context, id string) (r record, ok bool) {
	if r, ok = s.known.get(id); ok || s.shelf == nil {
		return r, ok
	}
	body, ok := s.shelf.detail(ctx, "osm:"+id)
	if !ok || json.Unmarshal(body, &r) != nil {
		return record{}, false
	}
	s.known.put(id, r)
	return r, true
}

func (s *Stack) keepRecord(ctx context.Context, r record) {
	s.known.put(r.ID, r)
	if body, err := json.Marshal(r); err == nil && s.shelf != nil {
		_ = s.shelf.putDetail(ctx, "osm:"+r.ID, body) // kept in memory either way
	}
}

// askRecords is one request to the service.
func (s *Stack) askRecords(ctx context.Context, ids []string) ([]record, error) {
	if err := s.spacer.wait(ctx); err != nil {
		return nil, err
	}
	q := url.Values{"osm_ids": {strings.ToUpper(strings.Join(ids, ","))}, "format": {"jsonv2"}, "extratags": {"1"}, "addressdetails": {"1"}, "accept-language": {"en"}}
	resp, err := s.h.Fetch.Get(ctx, stacksdk.FetchRequest{URL: s.lookupURL(ctx) + "/lookup?" + q.Encode(), Accept: "application/json", MaxBytes: maxLookupBytes})
	if err != nil {
		if code := stacksdk.CodeOf(err); code == stacksdk.CodeUnavailable || code == stacksdk.CodeDenied {
			return nil, mapError(err)
		}
		return nil, stacksdk.Errorf(stacksdk.CodeInternal, msgLookupDown)
	}
	return readRecords(resp.Body)
}

// lookupURL is the server that is asked: the owner's own choice when it is a plain https address, else the public one.
func (s *Stack) lookupURL(ctx context.Context) string {
	set := s.settings(ctx)
	u, err := url.Parse(set.LookupURL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return defaultLookupURL
	}
	return strings.TrimRight(set.LookupURL, "/")
}

type lookupAnswer struct {
	Type    string            `json:"osm_type"`
	ID      uint64            `json:"osm_id"`
	Lat     string            `json:"lat"`
	Lon     string            `json:"lon"`
	Kind    string            `json:"type"`
	Name    string            `json:"name"`
	Address map[string]string `json:"address"`
	Tags    map[string]string `json:"extratags"`
}

func readRecords(body []byte) ([]record, error) {
	var answers []lookupAnswer
	if err := json.Unmarshal(body, &answers); err != nil {
		return nil, stacksdk.Errorf(stacksdk.CodeInternal, "the service that knows about places gave an answer that could not be read")
	}
	var out []record
	for _, a := range answers {
		if r, ok := a.record(); ok {
			out = append(out, r)
		}
	}
	return out, nil
}

func (a lookupAnswer) record() (r record, ok bool) {
	lat, latErr := strconv.ParseFloat(a.Lat, 64)
	lon, lonErr := strconv.ParseFloat(a.Lon, 64)
	if latErr != nil || lonErr != nil || a.Type == "" {
		return r, false
	}
	r = record{
		ID: a.Type[:1] + strconv.FormatUint(a.ID, 10), Name: oneLine(a.Name, maxNameLen), Kind: poi{Subclass: a.Kind}.typeName(), At: Point{Lat: lat, Lon: lon},
		Address: addressWords(a.Address), Country: oneLine(a.Address["country_code"], 2), Tags: map[string]string{},
	}
	for k, v := range a.Tags {
		if len(r.Tags) < maxTags && len(k) <= maxNameLen {
			r.Tags[k] = oneLine(v, maxTagLen)
		}
	}
	return r, osmIDForm.MatchString(r.ID) && r.At.check() == nil
}

// addressWords is the address on one line, from the street to the town; the country is left out, since the owner looks at the map.
func addressWords(a map[string]string) string {
	street := strings.TrimSpace(a["house_number"] + " " + firstOf(a["road"], a["pedestrian"], a["footway"]))
	town := firstOf(a["city"], a["town"], a["village"], a["municipality"], a["hamlet"])
	return oneLine(joined("", street, firstOf(a["neighbourhood"], a["suburb"]), town, a["postcode"]), maxTagLen)
}
