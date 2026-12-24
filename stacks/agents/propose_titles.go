package agents

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/agents/sources"
	"llm-proxy-stacks/sdk"
)

// What a drafted reading of a core read is called (ADR-0177). Asked for the garden's temperature, a rain sensor and a weather alert, LFM2.5 24B showed three readings of
// the weather under those names, and the card then said what is not so.

// titleExtras are words that a title of any core reading may have, beside those the read itself has.
var titleExtras = wordSet(`average avg mean max maximum min minimum highest lowest peak level value reading number amount percent percentage degree unit
	hour hourly minute day daily week weekly weekend morning afternoon evening night tonight tomorrow monday tuesday wednesday thursday friday saturday sunday
	next coming later soon first second time date outside outdoor outdoors local here place chart graph trend table list overview summary report
	is it will how much many km kmh mph gb mb tb deg celsius fahrenheit`)

// readExtras are more words for the values of one core read. Words like alert, sensor or garden are left out on purpose.
var readExtras = map[string][]string{
	coreWeatherTool: {"temp", "sky", "speed", "rainfall", "probability", "expected", "feel", "warm", "cold"},
	coreMachineTool: {"load", "core", "drive", "main", "root", "home", "left", "available", "full", "utilization", "utilisation"},
}

// strayTitle says whether a title names a reading of a core read as something else: it has a word of that read, and one that is neither of it nor a common one. A title
// with no word of the read may be in another language, so nothing is said of it.
func strayTitle(pc panels.Piece) bool {
	own := slices.Concat([]string{pc.Tool}, coreNames[pc.Tool], coreTitles[pc.Tool], coreExtras[pc.Tool], splitWords(strings.ReplaceAll(pc.Path, "_", " ")))
	ofRead := func(w string) bool { return slices.Contains(own, w) || coreValues[pc.Tool][w] != "" }
	words := wordsOf(pc.Title)
	return slices.ContainsFunc(words, ofRead) && slices.ContainsFunc(words, func(w string) bool {
		return !ofRead(w) && !titleExtras[w] && !slices.Contains(readExtras[pc.Tool], w)
	})
}

// trueTitle is what a reading of a core read is: the name the usual layout gives it, or the one of its path with the day it is of.
func trueTitle(pc panels.Piece) string {
	if pc.Tool == coreWeatherTool {
		usual := weatherPieces(nil)
		if at := slices.IndexFunc(usual, func(u panels.Piece) bool { return u.Path == pc.Path && u.Kind == pc.Kind }); at >= 0 {
			return usual[at].Title
		}
		if at := slices.IndexFunc(usual, func(u panels.Piece) bool { return u.Path == pc.Path && !u.ShowsRows() && u.Kind != panels.KindChart }); at >= 0 {
			return usual[at].Title
		}
	}
	title, _ := panels.TitleOf(pc.Path)
	for start, day := range map[string]string{"days[0].": "Today ", "days[1].": "Tomorrow "} {
		if pc.Tool == coreWeatherTool && strings.HasPrefix(pc.Path, start) {
			return day + strings.ToLower(title)
		}
	}
	return title
}

// trueTitles gives the drafted readings of a core read that are named as something else their own names, and says which. A name that one of the owner's saved panels has
// for the same reading is the owner's and stays.
func trueTitles(pieces []panels.Piece, saved []panels.Panel) (out []panels.Piece, renamed []string) {
	out = slices.Clone(pieces)
	for i, pc := range out {
		if coreTold[pc.Tool] == "" || pc.Path == "" || !strayTitle(pc) || ownersTitle(pc, saved) {
			continue
		}
		out[i].Title = trueTitle(pc)
		renamed = append(renamed, fmt.Sprintf("“%s” is named “%s”", stacksdk.CleanText(pc.Title, 60), out[i].Title))
	}
	return out, renamed
}

// nameTruly is trueTitles for a draft; note is what the model is told of it.
func nameTruly(d *draftPanel, set settings) (note string) {
	if d.Pieces, d.renamed = trueTitles(d.Pieces, set.Panels); len(d.renamed) == 0 {
		return ""
	}
	return " " + renamedNote(d.renamed) + " If the owner asked for something else, say that it is not in the panel."
}

func ownersTitle(pc panels.Piece, saved []panels.Panel) bool {
	return slices.ContainsFunc(saved, func(p panels.Panel) bool {
		return slices.ContainsFunc(p.Pieces, func(own panels.Piece) bool {
			return own.Tool == pc.Tool && own.Path == pc.Path && own.Title == pc.Title
		})
	})
}

// renamedNote is the card's word on it, or "".
func renamedNote(renamed []string) string {
	if len(renamed) == 0 {
		return ""
	}
	return stacksdk.CleanText(strings.Join(renamed, ", ")+": that is what the reading is, and nothing else here was read for it.", maxPlainNote)
}

// coreCalled is what a core read is to the owner, beside other things.
var coreCalled = map[string]string{coreWeatherTool: "the weather at your saved place", coreMachineTool: "this computer"}

// readFrom names the saved sources and the servers' tools that a drafted panel reads, for the card: a "Music library size" was made of the films (2026-12-24), and only
// the owner can see that it is not what they meant. What the core reads says itself (reallyShows).
func readFrom(pieces []panels.Piece, t *toolsState, set settings) string {
	data := panelData(t, set)
	var from []string
	for _, pc := range pieces {
		name := ""
		if at := slices.IndexFunc(set.Sources, func(src sources.Source) bool { return sources.ToolName(src.Name) == pc.Tool }); at >= 0 {
			name = set.Sources[at].Name + ": " + cmp.Or(readNamed(pc), set.Sources[at].Reads[0].Name)
		} else if at := slices.IndexFunc(data, func(tl stacksdk.DynamicTool) bool { return tl.Name == pc.Tool }); at >= 0 && mcpclient.IsToolName(pc.Tool) {
			name = data[at].Source + ": " + bareTool(pc.Tool)
		}
		if name != "" && !slices.Contains(from, name) {
			from = append(from, name)
		}
	}
	if len(from) == 0 {
		return ""
	}
	for tool, name := range coreCalled {
		if slices.ContainsFunc(pieces, func(pc panels.Piece) bool { return pc.Tool == tool }) {
			from = append(from, name)
		}
	}
	slices.Sort(from[1:])
	return "Read from " + strings.Join(from, ", ") + "."
}

// readNamed is the read of a source that a piece names, or "".
func readNamed(pc panels.Piece) string {
	var args map[string]any
	if json.Unmarshal(pc.Args, &args) != nil {
		return ""
	}
	read, _ := args[sources.ReadArg].(string)
	return read
}

// cardNote is what the card says of a panel that the model drafted, or "".
func cardNote(d draftPanel, from string) string {
	notes := slices.DeleteFunc([]string{leftOutNote(d.leftOut), renamedNote(d.renamed), reallyShows(d.Title, d.Pieces), from}, func(note string) bool { return note == "" })
	return stacksdk.CleanText(strings.Join(notes, " "), maxPlainNote)
}
