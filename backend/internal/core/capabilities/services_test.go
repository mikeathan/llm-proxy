package capabilities

import (
	"strings"
	"testing"
)

func services() []Service {
	return []Service{
		{Kind: ServiceMCP, Name: "nodeherder", Status: ServiceReady, Ask: true, Guide: true, Panel: true, Tools: []Part{{Name: "mcp__nodeherder__query_device", About: "query_device"}}},
		{Kind: ServiceHTTP, Name: "jellyfin", Status: ServiceReady, Panel: true, Reads: []Part{{Name: "counts"}, {Name: "playing", About: "What is playing"}, {Name: "info"}, {Name: "logs"}}, Tools: []Part{{Name: "source__jellyfin"}}},
		{Kind: ServiceMCP, Name: "files", Status: ServiceFailing, Problem: "the server refused the sign-in"},
		{Kind: ServiceHTTP, Name: "pihole", Status: ServiceOff, Problem: "switched off", Tools: []Part{{Name: "source__pihole"}}},
	}
}

// Each saved service is a line of its own area: a ready one lists what it offers and suggests sentences made from the owner's own names; one
// that fails or is off says so and links to where it is fixed.
func TestBuildPanel_ServicesArea(t *testing.T) {
	visible := visibleAll()
	visible["mcp__nodeherder__query_device"], visible["source__jellyfin"], visible["propose_panel"] = true, true, true
	p := BuildPanel(Facts{Workspace: "ws", Visible: visible, Services: services()})

	nh := item(t, p, areaServices, "Ask nodeherder")
	if nh.Status != StatusReady || !strings.Contains(nh.Detail, "query_device") || !strings.Contains(nh.Detail, "asks before each call") {
		t.Fatalf("nodeherder: %+v", nh)
	}
	if nh.Try != "Read the nodeherder guide and tell me what you can do with it" || !containsText(nh.More, "Make a dashboard panel from nodeherder") {
		t.Errorf("suggestions: %+v", nh)
	}
	jf := item(t, p, areaServices, "Read jellyfin")
	if jf.Status != StatusReady || jf.Detail != "reads: counts, playing, info, logs" || jf.Try != "What does jellyfin say about counts?" {
		t.Fatalf("jellyfin: %+v", jf)
	}
	if len(jf.More) != 3 || jf.More[0].Say != "What does jellyfin say about playing?" || jf.More[2].Say != "Make a dashboard panel from jellyfin" {
		t.Errorf("more: %v", jf.More)
	}
	files := item(t, p, areaServices, "Ask files")
	if files.Status != StatusNeedsYou || !strings.Contains(files.Fix, "refused the sign-in") || files.FixTo != FixToAgentTools || files.Try != "" {
		t.Errorf("failing: %+v", files)
	}
	if ph := item(t, p, areaServices, "Read pihole"); ph.Status != StatusOff || ph.FixTo != FixToAgentTools {
		t.Errorf("off: %+v", ph)
	}
}

// A service the stack calls ready is not ready here unless this chat is shown its tool (a small window, a profile or a guardrail may hide it).
func TestBuildPanel_AServiceHiddenFromTheChatIsNotReady(t *testing.T) {
	p := BuildPanel(Facts{Workspace: "ws", Visible: visibleAll(), Services: services()[:1]})
	nh := item(t, p, areaServices, "Ask nodeherder")
	if nh.Status != StatusOff || nh.Try != "" || nh.Fix == "" {
		t.Fatalf("hidden: %+v", nh)
	}
	noPanel := services()[:1]
	noPanel[0].Panel = false
	p = BuildPanel(Facts{Workspace: "ws", Visible: map[string]bool{"mcp__nodeherder__query_device": true}, Services: noPanel})
	if nh := item(t, p, areaServices, "Ask nodeherder"); nh.Status != StatusReady || containsText(nh.More, "panel") {
		t.Errorf("no panel suggestion when no panel may read it: %+v", nh)
	}
}

func TestBuildPanel_NoServicesSaysHowToConnectOne(t *testing.T) {
	p := BuildPanel(Facts{Workspace: "ws", Visible: visibleAll()})
	it := item(t, p, areaServices, "Connect a service")
	if it.Status != StatusOff || it.FixTo != FixToAgentTools {
		t.Fatalf("connect: %+v", it)
	}
	if text := RenderPanel(p, false); !strings.Contains(text, "Your services") {
		t.Errorf("the text form has the area: %s", text)
	}
}

func containsText(list []Hint, part string) bool {
	for _, h := range list {
		if strings.Contains(h.Say, part) {
			return true
		}
	}
	return false
}

// says is the sentences of a line's hints, in order.
func says(list []Hint) []string {
	out := make([]string, 0, len(list))
	for _, h := range list {
		out = append(out, h.Say)
	}
	return out
}
