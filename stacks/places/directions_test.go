package places

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"llm-proxy-stacks/sdk"
)

// osrmStep is one step as the route service writes it.
func osrmStep(kind, modifier, name string, meters float64, more string) string {
	return fmt.Sprintf(`{"distance":%g,"mode":"walking","name":%q,"maneuver":{"type":%q,"modifier":%q,"location":[2.2945,48.8584]%s}}`, meters, name, kind, modifier, more)
}

// The line is the example of the polyline format: (38.5,-120.2), (40.7,-120.95), (43.252,-126.453).
const osrmLine = "_p~iF~ps|U_ulLnnqC_mqNvxq`@"

func osrmReply(fromSnap, toSnap float64, steps ...string) string {
	return fmt.Sprintf(`{"code":"Ok","routes":[{"distance":1208.6,"duration":969.4,"geometry":%q,"legs":[{"steps":[%s]}]}],"waypoints":[{"distance":%g},{"distance":%g}]}`, osrmLine, strings.Join(steps, ","), fromSnap, toSnap)
}

const walkAsk = `{"from":{"lat":48.858412,"lon":2.294487},"to":{"lat":48.86061,"lon":2.337644},"by":"walk"}`

var justArrive = osrmStep("arrive", "", "", 0, "")

func TestDirections_GivesTheWayInWordsAndItsLine(t *testing.T) {
	r := newRig(t)
	r.net.other = func(string) string {
		return osrmReply(5, 8,
			osrmStep("depart", "right", "", 81, ""),
			osrmStep("turn", "left", "Rue <b>Cler</b>\n", 200, ""),
			osrmStep("new name", "straight", "", 50, ""),
			strings.Replace(osrmStep("roundabout", "right", "Quai Branly", 300, ""), `"location"`, `"exit":2,"location"`, 1),
			osrmStep("exit roundabout", "right", "Quai Branly", 30, ""),
			osrmStep("arrive", "left", "", 0, ""))
	}
	var got Directions
	if err := r.do(t, "POST", RouteDirections, walkAsk, &got); err != nil {
		t.Fatal(err)
	}
	if got.By != "walk" || got.Meters != 1209 || got.Seconds != 969 || len(got.Notes) != 0 {
		t.Errorf("%+v", got)
	}
	if len(got.Line) != 3 || got.Line[0] != [2]float64{-120.2, 38.5} || got.Line[2] != [2]float64{-126.453, 43.252} {
		t.Errorf("longitude comes first: %v", got.Line)
	}
	want := []Step{{Text: "Start", Meters: 81}, {Text: "Turn left onto Rue <b>Cler</b>", Meters: 250}, {Text: "At the roundabout take the 2nd exit onto Quai Branly", Meters: 330}, {Text: "Arrive, on the left"}}
	if len(got.Steps) != len(want) {
		t.Fatalf("a nameless bit of the same way is no step of its own: %+v", got.Steps)
	}
	for i, w := range want {
		if got.Steps[i].Text != w.Text || got.Steps[i].Meters != w.Meters || got.Steps[i].At != tower {
			t.Errorf("%d: %+v, want %+v", i, got.Steps[i], w)
		}
	}
}

func TestDirections_AsksOneHostWithRoundedEndsForEachWayToTravel(t *testing.T) {
	for by, profile := range map[string]string{"walk": "foot", "cycle": "bike", "drive": "car"} {
		r := newRig(t)
		r.net.other = func(string) string { return osrmReply(0, 0, justArrive) }
		if err := r.do(t, "POST", RouteDirections, strings.Replace(walkAsk, "walk", by, 1), nil); err != nil {
			t.Fatal(err)
		}
		if len(r.net.asked) != 1 || !strings.HasPrefix(r.net.asked[0], "https://routing.openstreetmap.de/routed-"+profile+"/route/v1/driving/2.2945,48.8584;2.3376,48.8606?") {
			t.Errorf("%s: %v", by, r.net.asked)
		}
	}
}

func TestDirections_RefusesWhatItCannotAskAndAsksNobody(t *testing.T) {
	r := newRig(t)
	for name, body := range map[string]string{
		"no way to travel": strings.Replace(walkAsk, "walk", "", 1),
		"another way":      strings.Replace(walkAsk, "walk", "../car", 1),
		"no destination":   `{"from":{"lat":48.8584,"lon":2.2945},"by":"walk"}`,
		"off the map":      strings.Replace(walkAsk, "48.86061", "95", 1),
		"the same place":   `{"from":{"lat":48.8584,"lon":2.2945},"to":{"lat":48.85841,"lon":2.29451},"by":"walk"}`,
		"too far to walk":  strings.Replace(walkAsk, "48.86061", "51.5", 1),
		"no JSON":          `{`,
	} {
		if err := r.do(t, "POST", RouteDirections, body, nil); stacksdk.CodeOf(err) != stacksdk.CodeInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
	r.conf.turn(false)
	if err := r.do(t, "POST", RouteDirections, walkAsk, nil); stacksdk.CodeOf(err) != stacksdk.CodeUnavailable {
		t.Errorf("switched off: %v", err)
	}
	if len(r.net.asked) != 0 {
		t.Errorf("%v", r.net.asked)
	}
}

func TestDirections_SaysWhenAnEndIsFarFromAnyWay(t *testing.T) {
	r := newRig(t)
	r.net.other = func(string) string { return osrmReply(340, 20, justArrive) }
	var got Directions
	if err := r.do(t, "POST", RouteDirections, walkAsk, &got); err != nil || len(got.Notes) != 1 || !strings.Contains(got.Notes[0], "starts about 340 m") {
		t.Errorf("%v %v", got.Notes, err)
	}
	// A point at sea is moved to the nearest coast, however far, and the answer still says Ok.
	r.net.other = func(string) string { return osrmReply(0, 1800000, justArrive) }
	if err := r.do(t, "POST", RouteDirections, walkAsk, nil); err == nil || !strings.Contains(err.Error(), "destination") {
		t.Errorf("%v", err)
	}
}

func TestDirections_AnAnswerThatIsNoRouteIsAnErrorInPlainWords(t *testing.T) {
	ok := osrmReply(0, 0, justArrive)
	for name, body := range map[string]string{
		"an error page": "<html>busy", "no route": `{"code":"NoRoute","routes":[]}`, "Ok without one": `{"code":"Ok","routes":[],"waypoints":[]}`,
		"a line that is none": strings.Replace(ok, "_p~iF", "!!", 1), "a line that ends early": strings.Replace(ok, "vxq`@", "vxq`", 1),
		"a line off the map": strings.Replace(ok, "_p~iF", "_p~i~iF", 1), "a length below nothing": strings.Replace(ok, "1208.6", "-4", 1),
	} {
		r := newRig(t)
		r.net.other = func(string) string { return body }
		err := r.do(t, "POST", RouteDirections, walkAsk, nil)
		if stacksdk.CodeOf(err) != stacksdk.CodeInternal || strings.Contains(err.Error(), "48.8") {
			t.Errorf("%s: %v", name, err)
		}
	}
	r := newRig(t)
	r.net.fail = func(string) error {
		return stacksdk.Errorf(stacksdk.CodeUnavailable, "network or internet access is switched off")
	}
	if err := r.do(t, "POST", RouteDirections, walkAsk, nil); stacksdk.CodeOf(err) != stacksdk.CodeUnavailable {
		t.Errorf("the owner's own switch is said as such: %v", err)
	}
}

func TestDirections_OneRequestASecond(t *testing.T) {
	r := newRig(t)
	if New().wayfinding.every < time.Second {
		t.Error("the service asks for one request a second at most")
	}
	r.wayfinding.every = time.Hour
	r.net.other = func(string) string { return osrmReply(0, 0, justArrive) }
	if err := r.do(t, "POST", RouteDirections, walkAsk, nil); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	_, err := r.Handle(ctx, stacksdk.Request{Method: "POST", Path: RouteDirections, Body: []byte(walkAsk)})
	if stacksdk.CodeOf(err) != stacksdk.CodeTimeout || !strings.Contains(err.Error(), "route") || len(r.net.asked) != 1 {
		t.Errorf("%v, asked %d", err, len(r.net.asked))
	}
}

// Where the owner goes from is not kept: nothing of a route is left in memory or in a file.
func TestDirections_KeepsNothing(t *testing.T) {
	r := newRig(t)
	r.net.other = func(string) string { return osrmReply(0, 0, justArrive) }
	for range 2 {
		if err := r.do(t, "POST", RouteDirections, walkAsk, nil); err != nil {
			t.Fatal(err)
		}
	}
	if files, _ := json.Marshal(r.dir.files); len(r.net.asked) != 2 || strings.Contains(string(files), "48.8") {
		t.Errorf("%d asked, %s", len(r.net.asked), files)
	}
}

func TestStepWords(t *testing.T) {
	step := func(kind, modifier, name string) osrmManoeuvre {
		return osrmManoeuvre{Name: name, Maneuver: osrmTurn{Type: kind, Modifier: modifier}}
	}
	exit, ferry, pushed := step("off ramp", "slight left", ""), step("turn", "left", "Harbour Line"), step("continue", "straight", "High Street")
	exit.Destinations, exit.Exits = "M56, M6 (South): Birmingham, Northwich", "7"
	ferry.Mode, pushed.Mode = "ferry", "pushing bike"
	road := step("turn", "slight right", "Princess Street")
	road.Ref = "A34"
	for want, m := range map[string]osrmManoeuvre{
		"Turn sharply right onto High Street":   step("turn", "sharp right", "High Street"),
		"Bear right onto Princess Street (A34)": road,
		"At the end of the road, turn left":     step("end of road", "left", ""),
		"Keep left onto Mill Lane":              step("fork", "slight left", "Mill Lane"),
		"Join M56":                              step("merge", "slight right", "M56"),
		"Take exit 7 towards M56, M6 (South)":   exit,
		"Take the slip road onto Ring Road":     step("on ramp", "slight right", "Ring Road"),
		"Take the ferry (Harbour Line)":         ferry,
		"Walk your bike on High Street":         pushed,
		"Go around the roundabout":              step("rotary", "", ""),
		"Make a U-turn":                         step("turn", "uturn", ""),
		"Continue on Long Road":                 step("a new kind", "", "Long Road"),
		"Start on Short Road":                   step("depart", "left", "Short Road"),
		"Arrive":                                step("arrive", "", "Short Road"),
	} {
		if got := m.words(); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	for n, want := range map[int]string{1: "1st", 2: "2nd", 3: "3rd", 4: "4th", 11: "11th", 12: "12th", 21: "21st"} {
		if got := ordinal(n); got != want {
			t.Errorf("%d: %s", n, got)
		}
	}
}
