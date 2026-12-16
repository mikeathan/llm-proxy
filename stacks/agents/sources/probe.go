package sources

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"time"
)

// Finding a device's reads when it publishes no API description. Many devices on a home network (an air monitor, a smart plug, a light, a
// small server) answer JSON at a few paths their makers document, and publish no OpenAPI file. When "Find reads" finds no description and the
// owner typed no path, the stack asks the well-known paths below, one after another, with the source's own sign-in, through the guard. A path
// that answers JSON is offered as a read under the table's name and words; a path that refuses is listed as needing a sign-in. Nothing a
// device sent is offered, saved or shown to a model: the answer is read only to tell JSON from anything else. The owner then tests and saves
// as for any read.
//
// The table is data. Every entry is a plain GET of a path its maker documents as a read; a path that changes anything (a relay switch, a
// command other than a status) may never be added, and changing the list is a security review (Constitution I.5: this search is step-up like
// "listing a source's reads from its API description"). The paths come from each project's public API documentation (WLED, Shelly, Tasmota,
// AirGradient, Netdata, Glances, Jellyfin, Home Assistant, Philips Hue, Prometheus, Syncthing, Elgato, OctoPrint, AdGuard Home, Pi-hole);
// they were not run against each device here.
const (
	// maxProbePaths bounds the table, so one search sends at most this many requests after the description paths.
	maxProbePaths = 32
	// maxProbeBytes bounds one answer: it is read only to tell JSON, and a larger JSON answer is still offered by its type.
	maxProbeBytes = 256 << 10
	// catchAllRepeats is how many paths answering the very same bytes mark a device that answers anything with one reply.
	catchAllRepeats = 3
)

// probeTimeout bounds the whole probe, every try included, and probeTryTimeout one try, so a device that hangs on one path does not use up
// the search. Variables for the tests.
var (
	probeTimeout    = 20 * time.Second
	probeTryTimeout = 3 * time.Second
)

// ErrNothingFound is no description and no well-known path that answered with data.
var ErrNothingFound = errors.New("no API description was found, and none of the usual device paths answered with data: add reads by hand from the device's documentation")

// WellKnownPath is one entry of the table: the path, the name a read gets, and what it usually answers (the table's words, never the device's).
type WellKnownPath struct {
	Path  string
	Name  string
	About string
}

// WellKnown is the table, in the order it is asked: the device's root first, then makers' documented reads, then common generic ones.
var WellKnown = []WellKnownPath{
	{"/", "root", "The device's own answer at its address"},
	{"/measures/current", "air-now", "AirGradient air monitor: current readings (particles, CO2, temperature, humidity)"},
	{"/json/info", "wled-info", "WLED light: device information"},
	{"/json/state", "wled-state", "WLED light: on, brightness and effect"},
	{"/rpc/Shelly.GetStatus", "shelly-status", "Shelly (Gen 2 and later): status of every part"},
	{"/rpc/Shelly.GetDeviceInfo", "shelly-info", "Shelly (Gen 2 and later): device information"},
	{"/shelly", "shelly", "Shelly (Gen 1): device information"},
	{"/status", "status", "Status (Shelly Gen 1 and many other devices)"},
	{"/cm?cmnd=Status%200", "tasmota-status", "Tasmota: all status"},
	{"/cm?cmnd=Status%208", "tasmota-sensors", "Tasmota: sensor readings"},
	{"/elgato/accessory-info", "elgato-info", "Elgato light: accessory information"},
	{"/api/config", "hue-config", "Philips Hue bridge: public configuration"},
	{"/api/", "home-assistant", "Home Assistant: API check (needs a long-lived access token)"},
	{"/System/Info/Public", "jellyfin-info", "Jellyfin or Emby: public server information"},
	{"/api/v1/info", "netdata-info", "Netdata: agent information"},
	{"/api/4/quicklook", "glances", "Glances: CPU, memory and load"},
	{"/api/3/quicklook", "glances-3", "Glances (version 3): CPU, memory and load"},
	{"/api/v1/status/buildinfo", "prometheus", "Prometheus: build information"},
	{"/rest/noauth/health", "syncthing-health", "Syncthing: health"},
	{"/api/version", "api-version", "Version (OctoPrint and others)"},
	{"/control/status", "adguard-status", "AdGuard Home: status"},
	{"/api/info/version", "pihole-version", "Pi-hole (version 6): versions"},
	{"/api/health", "api-health", "Health (Grafana and others)"},
	{"/api/status", "api-status", "Status"},
	{"/api/v1/status", "api-v1-status", "Status (API version 1)"},
	{"/api/info", "api-info", "Information"},
	{"/info", "info", "Information"},
	{"/health", "health", "Health"},
}

// probeAnswer is what one try came to.
type probeAnswer int

const (
	probeNothing probeAnswer = iota
	probeData
	probeLocked
)

// probe asks every well-known path in turn and lists what answered. A refusal by the guard or a certificate the source does not trust stops it
// at once with that error; a device that answers nothing at all is unreachable.
func (r *Reader) probe(ctx context.Context, s Source, base *url.URL, si signIn) (Description, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	d := Description{Probed: true, Reads: []Candidate{}}
	seen := map[[32]byte][]Candidate{}
	reached := false
	for _, w := range WellKnown {
		if ctx.Err() != nil {
			d.Partial = true
			break
		}
		got, sum, err := r.tryWellKnown(ctx, s, base, si, w.Path)
		switch {
		case errors.Is(err, ErrTimeout) || errors.Is(err, ErrUnreachable):
			continue
		case err != nil:
			return Description{}, err
		}
		reached = true
		c := Candidate{Path: w.Path, Name: w.Name, About: w.About}
		switch got {
		case probeData:
			seen[sum] = append(seen[sum], c)
		case probeLocked:
			d.Locked = append(d.Locked, c)
		}
	}
	if !reached {
		return Description{}, ErrUnreachable
	}
	d.Reads = distinctAnswers(seen)
	if len(d.Reads) == 0 && len(d.Locked) == 0 {
		return Description{}, ErrNothingFound
	}
	return d, nil
}

// distinctAnswers keeps the paths in table order, leaving out every path whose answer catchAllRepeats or more paths gave byte for byte.
func distinctAnswers(seen map[[32]byte][]Candidate) []Candidate {
	keep := map[string]bool{}
	for _, list := range seen {
		if len(list) < catchAllRepeats {
			for _, c := range list {
				keep[c.Path] = true
			}
		}
	}
	out := []Candidate{}
	for _, w := range WellKnown {
		if keep[w.Path] {
			out = append(out, Candidate{Path: w.Path, Name: w.Name, About: w.About})
		}
	}
	return out
}

// tryWellKnown makes one GET under its own short limit and says whether it answered data (with the answer's digest, to tell a catch-all),
// refused for want of a sign-in, or neither.
func (r *Reader) tryWellKnown(ctx context.Context, s Source, base *url.URL, si signIn, path string) (probeAnswer, [32]byte, error) {
	u, err := joinPath(base, path)
	if err != nil {
		return probeNothing, [32]byte{}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, probeTryTimeout)
	defer cancel()
	raw, status, contentType, err := r.send(ctx, s, si, shot{}, u.String(), maxProbeBytes)
	switch {
	case errors.Is(err, errOverLimit):
		if isJSONType(contentType) {
			return probeData, sha256.Sum256([]byte(path)), nil
		}
		return probeNothing, [32]byte{}, nil
	case err != nil:
		return probeNothing, [32]byte{}, err
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return probeLocked, [32]byte{}, nil
	case status < 200 || status > 299 || isWebPage(contentType, raw) || !isJSONData(raw):
		return probeNothing, [32]byte{}, nil
	}
	return probeData, sha256.Sum256(raw), nil
}

// isJSONData says an answer is a JSON object or list (a bare number or string says too little to be a read).
func isJSONData(raw []byte) bool {
	t := bytes.TrimSpace(raw)
	return len(t) > 1 && (t[0] == '{' || t[0] == '[') && json.Valid(t)
}

func isJSONType(contentType string) bool {
	return bytes.Contains(bytes.ToLower([]byte(contentType)), []byte("json"))
}

// secretInPath says a table path carries a key in its query (never allowed: a key goes in the sign-in).
func secretInPath(path string) bool {
	u, err := url.Parse(path)
	return err != nil || secretInQuery(u) != ""
}
