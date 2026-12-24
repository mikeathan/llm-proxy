package places

import (
	"math"
	"strconv"
	"strings"
)

// The steps of a route in words. The service sends what kind of turn it is and the name of the way, which map contributors wrote, so a name is cleaned text.

type osrmManoeuvre struct {
	Distance float64 `json:"distance"`
	Name     string  `json:"name"`
	Ref      string  `json:"ref"`
	// Destinations and Exits are what the sign at a motorway exit says.
	Destinations string   `json:"destinations"`
	Exits        string   `json:"exits"`
	Mode         string   `json:"mode"`
	Maneuver     osrmTurn `json:"maneuver"`
}

type osrmTurn struct {
	Type     string    `json:"type"`
	Modifier string    `json:"modifier"`
	Exit     int       `json:"exit"`
	Location []float64 `json:"location"`
}

const (
	modeFerry  = "ferry"
	modePushed = "pushing bike"
)

var turnWords = map[string]string{
	"uturn": "Make a U-turn", "sharp right": "Turn sharply right", "right": "Turn right", "slight right": "Bear right", "straight": "Go straight on",
	"slight left": "Bear left", "left": "Turn left", "sharp left": "Turn sharply left",
}

// stepWords says each kind of step that is more than a turn; any other is said as "Continue".
var stepWords = map[string]func(m osrmManoeuvre) string{
	"depart":          func(m osrmManoeuvre) string { return m.along("Start") },
	"arrive":          func(m osrmManoeuvre) string { return "Arrive" + m.onSide() },
	"turn":            func(m osrmManoeuvre) string { return m.onto(m.turn()) },
	"continue":        func(m osrmManoeuvre) string { return m.onto(m.turn()) },
	"roundabout turn": func(m osrmManoeuvre) string { return m.onto("At the roundabout, " + lowerFirst(m.turn())) },
	"end of road":     func(m osrmManoeuvre) string { return m.onto("At the end of the road, " + lowerFirst(m.turn())) },
	"fork":            func(m osrmManoeuvre) string { return m.onto("Keep " + firstOf(m.side(), "straight on")) },
	"merge":           func(m osrmManoeuvre) string { return "Join " + firstOf(m.way(), "the road") },
	"on ramp":         func(m osrmManoeuvre) string { return m.towards("Take the slip road") },
	"off ramp": func(m osrmManoeuvre) string {
		return m.towards("Take " + firstOf(prefixed("exit ", oneLine(m.Exits, maxTypeLen)), "the exit"))
	},
	"roundabout": osrmManoeuvre.roundabout,
	"rotary":     osrmManoeuvre.roundabout,
}

// addSteps adds the steps to the list. What asks nothing of the traveller (a way that only changes its name to none, the far side of a roundabout) is added to
// the step before it.
func addSteps(list []Step, more []osrmManoeuvre) []Step {
	for _, m := range more {
		meters := int(math.Round(max(m.Distance, 0)))
		if len(list) > 0 && m.isMoreOfTheSame() {
			list[len(list)-1].Meters += meters
			continue
		}
		s := Step{Text: m.words(), Meters: meters}
		if at := m.Maneuver.Location; len(at) == 2 {
			s.At = Point{Lat: at[1], Lon: at[0]}
		}
		if s.At.check() == nil {
			list = append(list, s)
		}
	}
	return list
}

func (m osrmManoeuvre) isMoreOfTheSame() bool {
	switch m.Maneuver.Type {
	case "exit roundabout", "exit rotary":
		return true
	case "new name", "notification":
		return m.way() == "" && !m.special()
	}
	return false
}

func (m osrmManoeuvre) special() bool { return m.Mode == modeFerry || m.Mode == modePushed }

func (m osrmManoeuvre) words() string {
	kind := m.Maneuver.Type
	if kind != "arrive" {
		switch m.Mode {
		case modeFerry:
			if way := m.way(); way != "" {
				return "Take the ferry (" + way + ")"
			}
			return "Take the ferry"
		case modePushed:
			return m.along("Walk your bike")
		}
	}
	if say, ok := stepWords[kind]; ok {
		return say(m)
	}
	return m.along("Continue")
}

// way is the name of the way with its number.
func (m osrmManoeuvre) way() string {
	name, ref := oneLine(m.Name, maxNameLen), oneLine(m.Ref, maxTypeLen)
	if name == "" || ref == "" || name == ref {
		return firstOf(name, ref)
	}
	return name + " (" + ref + ")"
}

func (m osrmManoeuvre) turn() string { return firstOf(turnWords[m.Maneuver.Modifier], "Continue") }

func (m osrmManoeuvre) onto(words string) string  { return words + prefixed(" onto ", m.way()) }
func (m osrmManoeuvre) along(words string) string { return words + prefixed(" on ", m.way()) }

// towards prefers what the sign says: the numbers of the roads, without the towns after the colon.
func (m osrmManoeuvre) towards(words string) string {
	roads, _, _ := strings.Cut(m.Destinations, ":")
	if roads = oneLine(roads, maxNameLen); roads != "" {
		return words + " towards " + roads
	}
	return m.onto(words)
}

// side is left or right, or "" where it is neither.
func (m osrmManoeuvre) side() string {
	for _, side := range []string{"left", "right"} {
		if strings.HasSuffix(m.Maneuver.Modifier, side) {
			return side
		}
	}
	return ""
}

func (m osrmManoeuvre) onSide() string { return prefixed(", on the ", m.side()) }

func (m osrmManoeuvre) roundabout() string {
	if m.Maneuver.Exit < 1 {
		return m.onto("Go around the roundabout")
	}
	return m.onto("At the roundabout take the " + ordinal(m.Maneuver.Exit) + " exit")
}

// prefixed is the words with something before them, or nothing when there are none.
func prefixed(before, words string) string {
	if words == "" {
		return ""
	}
	return before + words
}

func lowerFirst(s string) string { return strings.ToLower(s[:1]) + s[1:] }

func ordinal(n int) string {
	end := "th"
	if tens := n % 100; tens < 11 || tens > 13 {
		switch n % 10 {
		case 1:
			end = "st"
		case 2:
			end = "nd"
		case 3:
			end = "rd"
		}
	}
	return strconv.Itoa(n) + end
}
