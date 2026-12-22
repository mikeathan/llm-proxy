package capabilities

import "strings"

// The ideas are what the panel opens on (ADR-0101, amended): a few things worth trying, by what they are for, each with a short title. An idea never
// brings a sentence of its own: it puts a title on one a ready line of the panel offers, so what cannot be done here is never suggested, and the words
// are kept in one place.

// Idea is one example: Say goes in the message box, for the owner to send, or to finish when it ends in a space.
type Idea struct {
	Title string `json:"title"`
	Say   string `json:"say"`
	Tool  string `json:"tool,omitempty"`
}

// IdeaGroup is the ideas for one purpose. The first idea of each group is the one the new chat shows.
type IdeaGroup struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Ideas []Idea `json:"ideas"`
}

// ideaDef titles one sentence. With start set, say is how the sentence begins (the rest is the owner's own source), and the first such sentence is taken.
type ideaDef struct {
	title, say string
	start      bool
}

const (
	sayWidgetGauge     = "Build a widget: a round gauge of this computer's memory and CPU use, green to red"
	sayWidgetCalc      = "Build a widget: a calculator with a history of the last sums"
	sayWidgetConvert   = "Build a widget: a unit converter for length, weight and temperature"
	sayWidgetTimer     = "Build a widget: a focus timer with work and break rounds"
	sayWidgetBill      = "Build a widget: split a bill between people, with a slider for the tip"
	sayWidgetSnake     = "Build a widget: a snake game for the arrow keys, and for swipes on a phone"
	sayWidgetGlobe     = "Build a widget: a rotating 3D globe drawn on a canvas"
	sayBoardNetwork    = "Make a board for my home network with its numbers in two columns"
	sayWatchDisk       = "Tell me when the disk is over 80%"
	sayWatchMemory     = "Tell me when memory is over 90%"
	sayAutoScan        = "Scan my network every night at 2"
	sayAutoFindings    = "Every morning at 8, tell me what the last network audit found"
	sayAutoWeather     = "Every morning at 7, tell me today's weather"
	sayPanelFrom       = "Make a dashboard panel from "
	sayScriptThat      = "Build a script that "
	sayWeatherThisWeek = "What is the weather like this week?"
	saySlowComputer    = "Why is my computer slow? What is using the CPU?"
	saySummarisePage   = "Summarise this page in three bullet points: "
	sayWhichIsBetter   = "Search the web and tell me which is better: "
	sayUnknownDevices  = "Are there devices nearby that I do not know?"
)

var ideaTable = []struct {
	id, title string
	ideas     []ideaDef
}{
	{"make", "Make something to use", []ideaDef{
		{title: "Live gauge", say: sayWidgetGauge}, {title: "Calculator", say: sayWidgetCalc}, {title: "Focus timer", say: sayWidgetTimer},
		{title: "Snake game", say: sayWidgetSnake}, {title: "Bill splitter", say: sayWidgetBill}, {title: "3D globe", say: sayWidgetGlobe},
	}},
	{"dashboard", "Put it on your dashboard", []ideaDef{
		{title: "Today's weather", say: weatherPanelSay}, {title: "Numbers from a service", say: sayPanelFrom, start: true},
		{title: "Home network board", say: sayBoardNetwork}, {title: "A ranking from your data", say: sayScriptThat, start: true},
	}},
	{"told", "Be told when it matters", []ideaDef{
		{title: "Disk filling up", say: sayWatchDisk}, {title: "Memory running out", say: sayWatchMemory},
		{title: "A reminder", say: "Remind me tomorrow at 9 to "}, {title: "News on a topic", say: "Follow the news about "},
	}},
	{"auto", "Have it done for you", []ideaDef{
		{title: "Nightly network scan", say: sayAutoScan}, {title: "Morning weather", say: sayAutoWeather}, {title: "Morning audit summary", say: sayAutoFindings},
		{title: "Work on it for days", say: "I want you to work on this over the next few days and tell me what you find: "},
	}},
	{"check", "Check your computer and network", []ideaDef{
		{title: "Slow computer", say: saySlowComputer}, {title: "What the audit found", say: "What did the last network audit find?"},
		{title: "Devices on my network", say: "Scan my network for devices"}, {title: "Unknown devices nearby", say: sayUnknownDevices},
		{title: "Leaked secrets", say: "Look for secrets in agent files"}, {title: "Changes on this computer", say: "Check this computer for changes"},
	}},
	{"find", "Look something up", []ideaDef{
		{title: "Which one is better", say: sayWhichIsBetter}, {title: "This week's weather", say: sayWeatherThisWeek},
		{title: "Short version of a page", say: saySummarisePage}, {title: "An earlier chat", say: "Find the chat where we talked about "},
	}},
}

// offeredSay is a sentence a ready line offers and the tool behind that line.
type offeredSay struct{ say, tool string }

func offeredSays(areas []Area) []offeredSay {
	var out []offeredSay
	for _, a := range areas {
		for _, it := range a.Items {
			if it.Status != StatusReady {
				continue
			}
			if it.Try != "" {
				out = append(out, offeredSay{it.Try, it.Tool})
			}
			for _, m := range it.More {
				out = append(out, offeredSay{m.Say, it.Tool})
			}
		}
	}
	return out
}

// find is the first offered sentence d titles. The sentence a line starts with ("Build a script that ") is not an example of itself.
func (d ideaDef) find(offered []offeredSay) (offeredSay, bool) {
	for _, o := range offered {
		if o.say == d.say && !d.start || d.start && o.say != d.say && strings.HasPrefix(o.say, d.say) {
			return o, true
		}
	}
	return offeredSay{}, false
}

// ideasOf is the ideas whose sentences the areas offer; a group with none is left out.
func ideasOf(areas []Area) []IdeaGroup {
	offered := offeredSays(areas)
	var out []IdeaGroup
	for _, g := range ideaTable {
		group := IdeaGroup{ID: g.id, Title: g.title}
		for _, d := range g.ideas {
			if o, ok := d.find(offered); ok {
				group.Ideas = append(group.Ideas, Idea{Title: d.title, Say: o.say, Tool: o.tool})
			}
		}
		if len(group.Ideas) > 0 {
			out = append(out, group)
		}
	}
	return out
}
