package agents

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/agents/sources"
)

// A panel template is the usual panel of a service the owner already has a source for (ADR-0113): "Add the usual panel for this source". The
// list is fixed in the repo and holds only what a real service has been seen to answer; the model is not asked and nothing is guessed. A template
// is offered for a source only when the source already has the read and the picked value it shows, so what it draws is what the owner tested.
type panelTemplate struct {
	ID    string
	Title string
	// ReadPath and FieldPath are the read (its path, query aside) and the value in its answer that the panel's one piece shows.
	ReadPath string
	// ReadPattern, when set, matches the read's path instead of ReadPath (a path that holds an id the owner's install chooses).
	ReadPattern *regexp.Regexp
	FieldPath   string
	// Evidence is where the paths were seen, so a new entry names its own.
	Evidence string
}

// panelTemplates are the usual panels. Pi-hole has none: its answers' value names are not recorded in the repo, and a template does not guess one
// (add an entry when a real answer has been seen; Find reads and the chat's draft cover it meanwhile).
var panelTemplates = []panelTemplate{
	{
		ID: "jellyfin-films", Title: "Films", ReadPath: "/Items/Counts", FieldPath: "MovieCount",
		Evidence: "services-and-panel-fixes.md (Jellyfin 12.4.0 answers /Items/Counts, checked 2026-12-02); sources_test.go uses MovieCount",
	},
	{
		// Portainer's Docker gateway answers exactly what Docker's ContainerList answers: a list whose items have Id, Names, Image, State and Status. A
		// number over a list shows the list's length (ADR-0109), so this is how many containers the environment has (the read adds all=true for the
		// stopped ones). The environment id in the path is the owner's own, hence the pattern.
		ID: "portainer-containers", Title: "Containers", ReadPattern: regexp.MustCompile(`^/api/endpoints/\d+/docker/containers/json$`), FieldPath: "[*].Id",
		Evidence: "docs.portainer.io/api/examples (GET /api/endpoints/<id>/docker/containers/json?all=true, 'identical to ContainerList of the Docker API'; X-API-Key header); Docker Engine API ContainerList items have Id",
	},
}

// templateOffer is one offered panel: ready to be saved through the panels route as it is.
type templateOffer struct {
	ID    string       `json:"id"`
	Title string       `json:"title"`
	Panel panels.Panel `json:"panel"`
}

func (t panelTemplate) matches(path string) bool {
	if t.ReadPattern != nil {
		return t.ReadPattern.MatchString(path)
	}
	return path == t.ReadPath
}

// offersFor is what the source's screen offers: its usual panels, then a panel of the picked values of each read no usual panel covers.
func offersFor(src sources.Source) []templateOffer {
	usual, covered := usualPanels(src)
	return append(usual, readPanelsFor(src, covered)...)
}

// usualPanels lists the usual panels this source can have now, and the reads they cover.
func usualPanels(src sources.Source) ([]templateOffer, map[string]bool) {
	var out []templateOffer
	covered := map[string]bool{}
	for _, tpl := range panelTemplates {
		for _, rd := range src.Reads {
			if !tpl.matches(pathOnly(rd.Path)) {
				continue
			}
			at := -1
			for i, f := range rd.Fields {
				if f.Path == tpl.FieldPath {
					at = i
					break
				}
			}
			if at < 0 {
				continue
			}
			covered[rd.Name] = true
			args, _ := json.Marshal(map[string]string{sources.ReadArg: rd.Name})
			out = append(out, templateOffer{ID: tpl.ID, Title: tpl.Title, Panel: panels.Panel{
				Title: tpl.Title,
				Pieces: []panels.Piece{{
					Kind: panels.KindNumber, Title: rd.Fields[at].Label, Tool: sources.ToolName(src.Name), Args: args,
					Path: "values[" + strconv.Itoa(at) + "].value",
				}},
			}})
			break
		}
	}
	return out, covered
}

// readPanelsFor offers, for each read with picked values, a panel of those values: one number piece each (a number piece writes text as text), in
// the order they were picked, at most panels.MaxPieces. It is what a source kept for panels only (ADR-0146) needs to reach the dashboard without a
// chat, and it shows only what the owner tested and picked, so nothing is guessed. Its refresh follows the source's own floor.
func readPanelsFor(src sources.Source, covered map[string]bool) []templateOffer {
	var out []templateOffer
	every := max(panels.DefaultEvery, src.Every)
	for _, rd := range src.Reads {
		if len(rd.Fields) == 0 || covered[rd.Name] {
			continue
		}
		args, _ := json.Marshal(map[string]string{sources.ReadArg: rd.Name})
		title := src.Name + " " + rd.Name
		p := panels.Panel{ID: "read-" + src.Name + "-" + rd.Name, Title: title, Every: every}
		for i, f := range rd.Fields[:min(len(rd.Fields), panels.MaxPieces)] {
			p.Pieces = append(p.Pieces, panels.Piece{Kind: panels.KindNumber, Title: f.Label, Tool: sources.ToolName(src.Name), Args: args, Path: "values[" + strconv.Itoa(i) + "].value"})
		}
		if len(p.ID) > panels.MaxIDLen {
			p.ID = ""
		}
		out = append(out, templateOffer{ID: "read-" + rd.Name, Title: title, Panel: p})
	}
	return out
}

// pathOnly is a read's path without its query.
func pathOnly(path string) string {
	p, _, _ := strings.Cut(path, "?")
	return p
}
