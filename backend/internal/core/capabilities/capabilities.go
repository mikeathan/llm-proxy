// Package capabilities answers "what can the assistant do right now, and what stops it": one entry per tool the registry knows,
// with whether it is on and, when it is not, how to turn it on. It is a pure view. It reads the facts that are static from the
// tool catalog in models (reach, read-only) and takes the live state from the caller; it grants nothing and cannot widen anything
// (Feature Builder Tier A, G2: only the owner's click widens access).
package capabilities

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"llm-proxy/models"
)

// maxSummary caps a one-line summary, in runes, so the list fits a small context window.
const maxSummary = 110

// ErrUnknownTool means a name is not a tool the registry knows. A draft that names one is refused.
var ErrUnknownTool = errors.New("unknown tool")

// Offer is one tool as the registry holds it: its schema text and whether it is on now. Fix says how to turn it on when it is not.
type Offer struct {
	Name        string
	Description string
	Available   bool
	Fix         string
}

// Entry is one line of the catalog.
type Entry struct {
	Tool      string
	Summary   string
	Category  string
	Reach     models.ToolReach
	ReadOnly  bool
	Available bool
	Fix       string
}

// Build turns the registry's offers into entries sorted by tool name. Reach and read-only come from the tool catalog; a tool outside
// it (an MCP tool) is general, mutating and has no reach recorded, as models.EffectOf treats it.
func Build(offers []Offer) []Entry {
	entries := make([]Entry, 0, len(offers))
	for _, o := range offers {
		e := Entry{Tool: o.Name, Summary: summarize(o.Description), Category: models.CategoryOf(o.Name), Available: o.Available, Fix: o.Fix}
		if spec, ok := models.SpecOf(o.Name); ok {
			e.Reach = spec.Reach
			e.ReadOnly = spec.Effect == models.EffectReadOnly
		}
		entries = append(entries, e)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Tool < entries[j].Tool })
	return entries
}

// Check reports ErrUnknownTool when name is not among the offers. An unavailable tool is known: the draft may name it and be told it is off.
func Check(offers []Offer, name string) error {
	for _, o := range offers {
		if o.Name == name {
			return nil
		}
	}
	names := make([]string, 0, len(offers))
	for _, o := range offers {
		if o.Available {
			names = append(names, o.Name)
		}
	}
	if near := Near(names, name); len(near) > 0 {
		return fmt.Errorf("%w: %q; did you mean: %s", ErrUnknownTool, name, strings.Join(near, ", "))
	}
	return fmt.Errorf("%w: %q; call capabilities with area \"tools\" for the names", ErrUnknownTool, name)
}

// maxNear bounds the names a refusal suggests.
const maxNear = 6

// Near lists the names a wrong one most likely meant, in order: those with the same last part (models drop the "mcp__server__" or "source__" before it) or
// that hold it or are held by it. It is nil when nothing is close.
func Near(names []string, wrong string) []string {
	last := func(n string) string { return n[strings.LastIndex(n, "__")+1:] }
	want := strings.Trim(last(strings.ToLower(strings.TrimSpace(wrong))), "_")
	if len(want) < 3 {
		return nil
	}
	var near []string
	for _, n := range names {
		have := strings.Trim(last(strings.ToLower(n)), "_")
		if strings.Contains(strings.ToLower(n), want) || (len(have) >= 3 && strings.Contains(want, have)) {
			near = append(near, n)
		}
	}
	sort.Strings(near)
	if len(near) > maxNear {
		near = near[:maxNear]
	}
	return near
}

// Render is the list the model reads: one line per tool, the unavailable ones saying how to turn them on.
func Render(entries []Entry) string {
	var b strings.Builder
	for _, e := range entries {
		if e.Available {
			fmt.Fprintf(&b, "%s: %s\n", e.Tool, e.Summary)
			continue
		}
		fmt.Fprintf(&b, "%s: not available.", e.Tool)
		if e.Fix != "" {
			b.WriteString(" " + e.Fix)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// Profile is one scan profile as the model reads it. Fix says how to turn it on when it is off.
type Profile struct {
	Name, Label, Purpose, Sends string
	On                          bool
	Fix                         string
}

// RenderProfiles is the scans the model may ask network_scan for: one line each, the off ones saying how to turn them on. It never
// shows a flag or a script name beyond the count, because the model cannot supply either: it picks a profile by name as the mode.
func RenderProfiles(ps []Profile) string {
	if len(ps) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\nScan profiles (pass the name as the mode of network_scan; nothing else about a scan can be chosen):\n")
	for _, p := range ps {
		if p.On {
			fmt.Fprintf(&b, "%s: %s Sends: %s\n", p.Name, p.Purpose, p.Sends)
			continue
		}
		fmt.Fprintf(&b, "%s: off.", p.Name)
		if p.Fix != "" {
			b.WriteString(" " + p.Fix)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// maxFoldersListed caps the folders the tool lists, so a long grant list cannot fill the context; the cut is said.
const maxFoldersListed = 10

// RenderFolders is the places outside the workspace the owner granted, one line each with what the file tools may do there. Empty when
// there are none: a chat with no grants reads nothing about them.
func RenderFolders(grants []models.FolderGrant) string {
	if len(grants) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\nFolders the owner granted, besides the workspace (use the full path with the file tools):\n")
	for i, g := range grants {
		if i == maxFoldersListed {
			fmt.Fprintf(&b, "and %d more.\n", len(grants)-maxFoldersListed)
			break
		}
		what := "read only"
		if g.Mode == models.GrantWrite {
			what = "read and change"
		}
		fmt.Fprintf(&b, "%s: %s\n", g.Path, what)
	}
	return b.String()
}

// summarize is the first sentence of a description, cut to maxSummary runes.
func summarize(description string) string {
	s := strings.Join(strings.Fields(description), " ")
	if i := strings.Index(s, ". "); i >= 0 {
		s = s[:i+1]
	}
	if r := []rune(s); len(r) > maxSummary {
		s = string(r[:maxSummary-1]) + "…"
	}
	return s
}
