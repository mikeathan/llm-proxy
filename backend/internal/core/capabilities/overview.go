package capabilities

import (
	"fmt"
	"strings"
)

// AreaTools is the area name that asks for the flat list of every tool, as the capabilities tool always gave it.
const AreaTools = "tools"

// RenderOverview is the short answer the capabilities tool gives with no area: one line for each area, with how many lines stand where and
// the id to ask for, then how to ask. It carries no item text, so it stays small however much the owner has set up, and the assistant
// asks for the one area a question needs instead of reading everything (the whole inventory never sits in the prompt). The owner's
// services are an area like the others, so a question about "my sources" finds them by id.
func RenderOverview(p Panel, brief bool) string {
	var b strings.Builder
	b.WriteString("What the assistant can do here, by area. Ask for one area's lines with capabilities(area=<id>), which for files also gives the granted folders and for network the scan profiles; area=tools lists every tool.\n")
	for _, a := range p.Areas {
		fmt.Fprintf(&b, "%s: %s%s — %s\n", a.ID, a.Title, summaryOf2(a, brief), counts(a))
	}
	return b.String()
}

// summaryOf2 is an area's summary in brackets; a connector reply leaves it out, as RenderPanel does, because it names where things are.
func summaryOf2(a Area, brief bool) string {
	if brief || strings.TrimSpace(a.Summary) == "" {
		return ""
	}
	return " (" + a.Summary + ")"
}

// counts is how many lines of an area are ready, need the owner, or are off.
func counts(a Area) string {
	var ready, needs, off int
	for _, it := range a.Items {
		switch it.Status {
		case StatusReady:
			ready++
		case StatusNeedsYou:
			needs++
		default:
			off++
		}
	}
	parts := []string{fmt.Sprintf("%d ready", ready)}
	if needs > 0 {
		parts = append(parts, fmt.Sprintf("%d need the owner", needs))
	}
	if off > 0 {
		parts = append(parts, fmt.Sprintf("%d not available", off))
	}
	return strings.Join(parts, ", ")
}

// RenderArea is one area's lines, as RenderPanel writes them; ok is false for an id that is no area of the panel.
func RenderArea(p Panel, id string, brief bool) (string, bool) {
	for _, a := range p.Areas {
		if a.ID == id {
			return RenderPanel(Panel{Areas: []Area{a}}, brief), true
		}
	}
	return "", false
}

// AreaIDs are the ids of the panel's areas, in order, for a refusal that names what to ask for.
func AreaIDs(p Panel) []string {
	ids := make([]string, len(p.Areas))
	for i, a := range p.Areas {
		ids[i] = a.ID
	}
	return ids
}
