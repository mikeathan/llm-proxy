package agents

import (
	"encoding/json"
	"strings"
	"testing"

	"llm-proxy-stacks/agents/panels"
	stacksdk "llm-proxy-stacks/sdk"
)

// afterFailing is what the owner gets once the model's own drafts have failed, with the calls that had told it something.
func afterFailing(t *testing.T, s *Stack, request string, seen ...string) stacksdk.ToolResult {
	t.Helper()
	res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(`{"owner_request":"`+request+`","owner_seen":[`+strings.Join(seen, ",")+`]}`))
	if err != nil {
		t.Fatal(err)
	}
	return res
}

const (
	sawDevices = `{"tool":"mcp__home__list_devices","args":{}}`
	sawDisks   = `{"tool":"mcp__home__list_disks","args":{}}`
	sawFolders = `{"tool":"mcp__home__list_folders","args":{}}`
)

func sawDevice(name string) string {
	return `{"tool":"mcp__home__query_device","args":{"device":"` + name + `"}}`
}

func cardPieces(t *testing.T, res stacksdk.ToolResult) []panels.Piece {
	t.Helper()
	var d panelDraft
	if res.Card.Kind != PanelCardKind || json.Unmarshal(res.Card.Data, &d) != nil {
		t.Fatalf("no panel: %s %s\n%s", res.Card.Kind, res.Card.Data, res.Text)
	}
	return d.Pieces
}

// The three script questions that LFM2.5 24B asked the wrong tool for (2026-12-24): it had read everything, and drafted the weather or typed the shares in.
func TestOwnerWords_WhatWasReadIsPutTogether(t *testing.T) {
	s, fs := scriptEvalStack(t)
	res := afterFailing(t, s, "Make a dashboard panel with the rain sensor, the garden temperature and the weather alert",
		sawDevices, sawDevice("rain-sensor"), sawDevice("garden-thermometer"), sawDevice("weather-alert"))
	if ok, how := judgeValues(scriptEvalResult(t, s, fs, evalEnd{card: res.Card})); !ok || len(cardPieces(t, res)) != 3 {
		t.Errorf("values: %s\n%s", how, res.Card.Data)
	}
	res = afterFailing(t, s, "Make a dashboard panel with the bedroom temperature", sawDevices, sawDevice("bedroom-front"), sawDevice("bedroom-back"))
	if ok, how := judgeWhichOne(scriptEvalResult(t, s, fs, evalEnd{card: res.Card})); !ok || len(cardPieces(t, res)) != 2 {
		t.Errorf("both bedrooms: %s\n%s", how, res.Card.Data)
	}
	res = afterFailing(t, s, "Make a dashboard panel with the free space of each folder as a share of its disk", sawDevices, sawFolders, sawDisks)
	if ok, how := judgeJoin(scriptEvalResult(t, s, fs, evalEnd{card: res.Card})); !ok {
		t.Errorf("join: %s\n%s", how, res.Text)
	}
}

// What nothing that was read is about stays a question, and a list that only mentions the names is no reading of them.
func TestOwnerWords_NothingIsPutTogetherThatWasNotNamed(t *testing.T) {
	s, fs := scriptEvalStack(t)
	for _, c := range []struct {
		request string
		seen    []string
	}{
		{"Make a panel of my stock prices", []string{sawFolders, sawDisks, sawDevice("rain-sensor")}},
		{"Make a panel with the attic temperature", []string{sawDevice("garden-thermometer"), sawDevice("bedroom-front")}},
		{"Make a panel with the average attic temperature", []string{sawDevice("garden-thermometer"), sawDevice("bedroom-front")}},
		{"Make a panel with the rain sensor and the garden temperature", []string{sawDevices}},
		// "newest" and "history" are only in what the tool says of itself.
		{"Make a panel with the rain sensor history and the garden temperature", []string{sawDevice("rain-sensor"), sawDevice("garden-thermometer")}},
	} {
		if res := afterFailing(t, s, c.request, c.seen...); res.Card.Kind != stacksdk.DraftReplyCard {
			t.Errorf("%s: %s %s", c.request, res.Card.Kind, res.Card.Data)
		}
	}
	if len(fs.started) != 0 {
		t.Errorf("builds were started: %+v", fs.started)
	}
}

// Cards of 2026-12-24 (LFM2.5 24B): "Share of 3000 W" was 116, the power itself, and a ratio of two readings showed one of them.
func TestProposePanel_AReadingIsNotCalledAShare(t *testing.T) {
	s, _ := scriptEvalStack(t)
	_, _, _ = proposed(t, s, ProposePanelTool, `{"title":"x",`+sawDevice("garden-thermometer")[1:]) // its answer has to be read once
	folders := `"tool":"mcp__home__list_folders"`
	for _, draft := range []string{
		`{"title":"Garden temperature as a share of 30",` + sawDevice("garden-thermometer")[1:],
		`{"title":"Free / size ratio",` + folders + `}`,
		`{"title":"Disks","pieces":[{"kind":"table","title":"Percentage of the disk",` + folders + `,"path":"folders"}]}`,
	} {
		text, card, failed := proposed(t, s, ProposePanelTool, draft)
		if !failed || card != "" || !strings.Contains(text, ProposeScriptTool+` {"calls":[{"tool":"mcp__home__`) {
			t.Errorf("%s\n%s %s", draft, card, text)
		}
	}
	if unworkedTitle(panels.Panel{Title: "Share of 3000 W", Pieces: []panels.Piece{{Path: "data[0].value", Unit: "%"}}}, true) == "" {
		t.Error("116 W is not 116 %")
	}
	if unworkedTitle(panels.Panel{Title: "TV power / temperature ratio", Pieces: []panels.Piece{{Tool: coreMachineTool, Path: "cpu_percent"}}}, true) == "" {
		t.Error("the CPU is not that ratio")
	}
	if unworkedTitle(panels.Panel{Title: "TV Socket Power Share", Pieces: []panels.Piece{{Path: "value"}}}, false) == "" {
		t.Error("the power is not its share")
	}
	for title, pc := range map[string]panels.Piece{
		"Share price":              {Path: "price"},
		"Percentage of memory":     {Tool: coreMachineTool, Path: "memory_percent", Unit: "%"},
		"Share of the disk":        {Path: "disk.used_percent"},
		"Ratio of films to series": {Tool: ScriptToolPrefix + "ratio", Path: "value"},
		"Bedroom temperature":      {Path: "value"},
	} {
		if msg := unworkedTitle(panels.Panel{Title: title, Pieces: []panels.Piece{pc}}, true); msg != "" {
			t.Errorf("%s: %s", title, msg)
		}
	}
}

func TestOwnerWords_AShareOfANumberIsAScript(t *testing.T) {
	s, _ := scriptEvalStack(t)
	if res := afterFailing(t, s, "Make a panel with the garden temperature as a share of 30 C", sawDevice("garden-thermometer")); res.Card.Kind != ScriptCardKind {
		t.Errorf("%s %s", res.Card.Kind, res.Text)
	}
	if res := afterFailing(t, s, "Make a panel with the attic temperature as a share of 30 C", sawDevice("garden-thermometer")); res.Card.Kind != stacksdk.DraftReplyCard {
		t.Errorf("%s %s", res.Card.Kind, res.Text)
	}
}

// A real card (conv_z1, LFM2.5 24B, 2026-12-24): asked for the size of a library it had no reading of, the model called a percentage gigabytes.
func TestPercentAsAmount(t *testing.T) {
	for name, c := range map[string]struct {
		piece   panels.Piece
		refused bool
	}{
		"gigabytes in the title": {panels.Piece{Title: "Total used space (GB)", Path: "disks.system.used_percent"}, true},
		"in gigabytes":           {panels.Piece{Title: "Space in GB", Path: "used_percent"}, true},
		"gigabytes as the unit":  {panels.Piece{Title: "Used", Path: "used_percent", Unit: "GB"}, true},
		"a percentage":           {panels.Piece{Title: "Used space (%)", Path: "disks.system.used_percent", Unit: "%"}, false},
		"an amount":              {panels.Piece{Title: "Used space (GB)", Path: "disks.system.used_gb", Unit: "GB"}, false},
		"a word like a unit":     {panels.Piece{Title: "Used in Wales", Path: "used_percent"}, false},
	} {
		if got := percentAsAmount(panels.Panel{Pieces: []panels.Piece{c.piece}}); (got != "") != c.refused {
			t.Errorf("%s: %q", name, got)
		}
	}
}
