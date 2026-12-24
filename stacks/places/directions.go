package places

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"time"

	"llm-proxy-stacks/sdk"
)

// The way from one point to another comes from the public OSRM server of FOSSGIS, over OpenStreetMap's data (ADR-0181). Its terms
// (https://routing.openstreetmap.de/about.html) are kept here: one request a second at most, only when the owner asks, and the page shows its credit with a
// link to mend the map. It needs no key and knows nothing of traffic. Both ends are sent to about 10 m, because a route needs the right street; nothing of
// a route is kept here, so a position is not remembered longer than its owner was told.
const (
	routeHost      = "https://routing.openstreetmap.de/"
	routeEvery     = 1100 * time.Millisecond
	maxRouteBytes  = MaxTileBytes
	maxLinePoints  = 100_000
	maxSteps       = 600
	sameSpotMeters = 10
	// farFromWay is how far an end may be from the nearest way before it is said, offTheWay before the route is of no use.
	farFromWay = 100
	offTheWay  = 5000
	lineUnit   = 1e5
)

const (
	msgRouteDown    = "the route service could not be reached; try again in a moment"
	msgNoRoute      = "the route service gave no route: there may be no way between these two places like this, or it is busy just now"
	msgRouteTooLong = "that route is too long to show; choose places that are closer together"
)

// travel is one way to go: the server's path for it, and how far apart the ends may be in a straight line.
type travel struct {
	path      string
	maxMeters float64
}

var travels = map[string]travel{
	"walk":  {"routed-foot", 100_000},
	"cycle": {"routed-bike", 300_000},
	"drive": {"routed-car", 1_000_000},
}

type directionsBody struct {
	From Point  `json:"from"`
	To   Point  `json:"to"`
	By   string `json:"by"`
}

// Step is one thing to do on the way, and how far it is until the next.
type Step struct {
	Text   string `json:"text"`
	Meters int    `json:"meters"`
	At     Point  `json:"at"`
}

// Directions is one way from a point to another. Line holds [longitude, latitude], as the map draws it.
type Directions struct {
	By      string       `json:"by"`
	Meters  int          `json:"meters"`
	Seconds int          `json:"seconds"`
	Line    [][2]float64 `json:"line"`
	Steps   []Step       `json:"steps"`
	Notes   []string     `json:"notes,omitempty"`
}

// osrmAnswer is what is read of the service's answer.
type osrmAnswer struct {
	Code      string      `json:"code"`
	Routes    []osrmRoute `json:"routes"`
	Waypoints []struct {
		// Distance is how far the end was moved to stand on a way.
		Distance float64 `json:"distance"`
	} `json:"waypoints"`
}

type osrmRoute struct {
	Distance float64 `json:"distance"`
	Duration float64 `json:"duration"`
	Geometry string  `json:"geometry"`
	Legs     []struct {
		Steps []osrmManoeuvre `json:"steps"`
	} `json:"legs"`
}

func (s *Stack) handleDirections(ctx context.Context, body []byte) (Directions, error) {
	var b directionsBody
	if err := decode(body, &b); err != nil {
		return Directions{}, err
	}
	return s.directions(ctx, b)
}

// directions asks for the way between two points.
func (s *Stack) directions(ctx context.Context, b directionsBody) (Directions, error) {
	how, err := b.check()
	if err != nil {
		return Directions{}, err
	}
	if err := s.wayfinding.wait(ctx); err != nil {
		return Directions{}, err
	}
	// The server has one kind of travel at each path; the word "driving" is only part of the address.
	at := fmt.Sprintf("%s%s/route/v1/driving/%s;%s?%s", routeHost, how.path, b.From.forRoute(), b.To.forRoute(),
		url.Values{"overview": {"full"}, "geometries": {"polyline"}, "steps": {"true"}, "alternatives": {"false"}, "generate_hints": {"false"}}.Encode())
	resp, err := s.h.Fetch.Get(ctx, stacksdk.FetchRequest{URL: at, Accept: "application/json", MaxBytes: maxRouteBytes})
	if err != nil {
		return Directions{}, routeError(err)
	}
	if resp.Truncated {
		return Directions{}, stacksdk.Errorf(stacksdk.CodeInvalid, msgRouteTooLong)
	}
	return readDirections(resp.Body, b.By)
}

func (b directionsBody) check() (travel, error) {
	how, ok := travels[b.By]
	if !ok {
		return how, stacksdk.Errorf(stacksdk.CodeInvalid, "say how to travel: walk, cycle or drive")
	}
	if b.From.check() != nil || b.To.check() != nil {
		return how, stacksdk.Errorf(stacksdk.CodeInvalid, "a route needs a start and a destination on the map")
	}
	switch apart := b.From.metersTo(b.To); {
	case apart < sameSpotMeters:
		return how, stacksdk.Errorf(stacksdk.CodeInvalid, "the start and the destination are the same place")
	case apart > how.maxMeters:
		return how, stacksdk.Errorf(stacksdk.CodeInvalid, fmt.Sprintf("that is too far to %s: choose places at most %.0f km apart, or another way to travel", b.By, how.maxMeters/1000))
	}
	return how, nil
}

// forRoute is the point as the route service sees it: longitude first, to four decimals (about 10 m).
func (p Point) forRoute() string {
	return strconv.FormatFloat(p.Lon, 'f', 4, 64) + "," + strconv.FormatFloat(p.Lat, 'f', 4, 64)
}

// routeError says what went wrong. The Fetch port does not tell "there is no route" from "too busy", so neither does this.
func routeError(err error) error {
	switch stacksdk.CodeOf(err) {
	case stacksdk.CodeUnavailable, stacksdk.CodeDenied:
		return mapError(err)
	case stacksdk.CodeTimeout:
		return stacksdk.Errorf(stacksdk.CodeTimeout, msgRouteDown)
	}
	return stacksdk.Errorf(stacksdk.CodeInternal, msgNoRoute)
}

func readDirections(body []byte, by string) (Directions, error) {
	var a osrmAnswer
	if json.Unmarshal(body, &a) != nil || a.Code != "Ok" || len(a.Routes) == 0 || len(a.Waypoints) != 2 {
		return Directions{}, stacksdk.Errorf(stacksdk.CodeInternal, msgNoRoute)
	}
	notes, err := awayFromWay(a.Waypoints[0].Distance, a.Waypoints[1].Distance)
	if err != nil {
		return Directions{}, err
	}
	r := a.Routes[0]
	line, ok := readLine(r.Geometry)
	if !ok || r.Distance < 0 || r.Duration < 0 {
		return Directions{}, stacksdk.Errorf(stacksdk.CodeInternal, "the route service gave an answer that could not be read")
	}
	d := Directions{By: by, Meters: int(math.Round(r.Distance)), Seconds: int(math.Round(r.Duration)), Line: line, Steps: []Step{}, Notes: notes}
	for _, leg := range r.Legs {
		d.Steps = addSteps(d.Steps, leg.Steps)
	}
	if len(d.Steps) > maxSteps {
		d.Steps = d.Steps[:maxSteps]
		d.Notes = append(d.Notes, fmt.Sprintf("Only the first %d steps are listed; the line on the map is whole.", maxSteps))
	}
	return d, nil
}

// awayFromWay looks at how far the ends were moved to the nearest way: the service moves a point at sea to a coast far off and still says Ok.
func awayFromWay(from, to float64) (notes []string, err error) {
	for _, end := range []struct {
		meters     float64
		name, does string
	}{{from, "start", "starts"}, {to, "destination", "ends"}} {
		if end.meters > offTheWay {
			return nil, stacksdk.Errorf(stacksdk.CodeInvalid, "there is no way near the "+end.name+" to travel like this")
		}
		if end.meters > farFromWay {
			notes = append(notes, fmt.Sprintf("The route %s about %s from the %s, at the nearest way.", end.does, distanceWords(int(end.meters)), end.name))
		}
	}
	return notes, nil
}

// readLine reads a line in the polyline format with five decimals: https://developers.google.com/maps/documentation/utilities/polylinealgorithm.
func readLine(s string) (line [][2]float64, ok bool) {
	var lat, lon int
	for len(s) > 0 {
		var dLat, dLon int
		if dLat, s, ok = lineNumber(s); !ok {
			return nil, false
		}
		if dLon, s, ok = lineNumber(s); !ok {
			return nil, false
		}
		lat, lon = lat+dLat, lon+dLon
		p := Point{Lat: float64(lat) / lineUnit, Lon: float64(lon) / lineUnit}
		if p.check() != nil || len(line) == maxLinePoints {
			return nil, false
		}
		line = append(line, [2]float64{p.Lon, p.Lat})
	}
	return line, len(line) > 1
}

// lineNumber reads one number off the front of a line: groups of five bits, the lowest first, each as a printable character.
func lineNumber(s string) (n int, rest string, ok bool) {
	const first, more, longest = 63, 0x20, 6
	for i := 0; i < len(s) && i < longest; i++ {
		b := int(s[i]) - first
		if b < 0 || b >= 2*more {
			return 0, "", false
		}
		n |= (b & (more - 1)) << (5 * i)
		if b < more {
			if n&1 != 0 {
				return ^(n >> 1), s[i+1:], true
			}
			return n >> 1, s[i+1:], true
		}
	}
	return 0, "", false
}
