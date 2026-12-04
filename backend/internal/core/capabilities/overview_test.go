package capabilities

import (
	"strings"
	"testing"
)

func overviewPanel() Panel {
	return Panel{Areas: []Area{
		{ID: "network", Title: "Network", Summary: "ranges: 192.168.50.0/24", Items: []Item{
			{Label: "Scan", Status: StatusReady}, {Label: "Audit", Status: StatusReady}, {Label: "Deep scan", Status: StatusOff, Fix: "Turn it on."},
		}},
		{ID: "services", Title: "Your services", Summary: "1 of 2 ready", Items: []Item{
			{Label: "jellyfin (HTTP source)", Status: StatusReady}, {Label: "nodeherder (MCP server)", Status: StatusNeedsYou, Fix: "Not working."},
		}},
	}}
}

func TestRenderOverview_OneLinePerAreaWithTheIDAndCounts_NoItemText(t *testing.T) {
	out := RenderOverview(overviewPanel(), false)
	for _, want := range []string{
		"capabilities(area=<id>)", "area=tools",
		"network: Network (ranges: 192.168.50.0/24) — 2 ready, 1 not available",
		"services: Your services (1 of 2 ready) — 1 ready, 1 need the owner",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("overview lacks %q:\n%s", want, out)
		}
	}
	for _, leak := range []string{"jellyfin", "Deep scan", "Turn it on"} {
		if strings.Contains(out, leak) {
			t.Errorf("the overview carries item text %q, so it would grow with the owner's setup:\n%s", leak, out)
		}
	}
}

func TestRenderOverview_ABriefReplyLeavesOutWhereThingsAre(t *testing.T) {
	out := RenderOverview(overviewPanel(), true)
	if strings.Contains(out, "192.168.50.0/24") || !strings.Contains(out, "network: Network — ") {
		t.Errorf("a connector reply names no range:\n%s", out)
	}
}

func TestRenderArea_OneAreasLinesOrNotFound(t *testing.T) {
	out, ok := RenderArea(overviewPanel(), "services", false)
	if !ok || !strings.Contains(out, "jellyfin (HTTP source)") || !strings.Contains(out, "Not working.") || strings.Contains(out, "Scan") {
		t.Fatalf("services area: %v\n%s", ok, out)
	}
	if _, ok := RenderArea(overviewPanel(), "nope", false); ok {
		t.Error("an unknown area is not found")
	}
	if got := AreaIDs(overviewPanel()); len(got) != 2 || got[0] != "network" || got[1] != "services" {
		t.Errorf("ids = %v", got)
	}
}
