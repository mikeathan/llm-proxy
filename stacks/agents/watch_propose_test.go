package agents

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"llm-proxy-stacks/agents/valuewatch"
	"llm-proxy-stacks/sdk"
)

const proposeDisk = `{"label":"System disk","source":"@core","read":"machine","field":"disks.system.used_percent","op":"above","value":80,"every":900}`

type watchDraftCard struct {
	Watch    valuewatch.Watch `json:"watch"`
	Now      string           `json:"now"`
	Channels []string         `json:"channels"`
}

func proposeWatch(t *testing.T, s *Stack, args string) stacksdk.ToolResult {
	t.Helper()
	res, err := s.CallDynamic(t.Context(), ProposeWatchTool, json.RawMessage(args))
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestProposeWatch_ChecksReadsOnceAndSavesNothing(t *testing.T) {
	s, _, _, _ := startedWithMachine(t, &fakeMachine{view: diskView(84)})
	res := proposeWatch(t, s, proposeDisk)
	if res.IsError || res.Card.Kind != WatchCardKind {
		t.Fatalf("%+v", res)
	}
	var card watchDraftCard
	if err := json.Unmarshal(res.Card.Data, &card); err != nil {
		t.Fatal(err)
	}
	if card.Watch.ID != "system-disk" || card.Watch.Source != "@core" || card.Watch.Value != 80 || card.Watch.Every != 900 || !card.Watch.Enabled || card.Now != "84" || !slices.Equal(card.Channels, []string{"telegram"}) {
		t.Errorf("the card carries the checked watch, the value now and where it would be sent: %+v", card)
	}
	if !strings.Contains(res.Text, "not saved") || !strings.Contains(res.Text, "84") {
		t.Errorf("the model is told it is a draft and what the number is: %q", res.Text)
	}
	if _, out := call(t, s, http.MethodGet, RouteValueWatches, ""); len(out["watches"].([]any)) != 0 {
		t.Errorf("a proposal writes nothing: %v", out)
	}
}

func TestProposeWatch_RefusesInWordsTheModelCanActOn(t *testing.T) {
	m := &fakeMachine{view: diskView(84)}
	s, _, f, _ := startedWithMachine(t, m)
	call(t, s, http.MethodPost, RouteValueWatches, diskWatch)
	for name, c := range map[string]struct{ args, want string }{
		"home is not reported":    {strings.Replace(proposeDisk, "disks.system", "disks.home", 1), "only the system disk"},
		"a field not offered":     {strings.Replace(proposeDisk, "disks.system.used_percent", "disks.system.path", 1), "no number"},
		"no line for above":       {`{"label":"x","source":"@core","read":"machine","field":"cpu_percent","op":"above"}`, "line"},
		"a move needs percent":    {`{"label":"x","source":"@core","read":"machine","field":"cpu_percent","op":"moves","value":0}`, "percent"},
		"an unknown op":           {strings.Replace(proposeDisk, `"above"`, `"near"`, 1), "above, below"},
		"too often":               {strings.Replace(proposeDisk, `"every":900`, `"every":60`, 1), "5 minutes"},
		"an unknown source":       {strings.Replace(proposeDisk, "@core", "nope", 1), "no source"},
		"the same line again":     {proposeDisk, "already"},
		"arguments not an object": {`[1]`, "arguments"},
	} {
		res := proposeWatch(t, s, c.args)
		if !res.IsError || res.Card.Kind != "" || !strings.Contains(res.Text, c.want) {
			t.Errorf("%s: want a refusal mentioning %q, got %+v", name, c.want, res)
		}
	}
	f.mu.Lock()
	f.channels = nil
	f.mu.Unlock()
	other := `{"label":"CPU","source":"@core","read":"machine","field":"cpu_percent","op":"above","value":90}`
	if res := proposeWatch(t, s, other); !res.IsError || !strings.Contains(res.Text, "connector") {
		t.Errorf("no connector switched on: a message would have nowhere to go: %+v", res)
	}
}

func TestProposeWatch_AMissingNumberIsRefusedNeverZero(t *testing.T) {
	s, _, _, _ := startedWithMachine(t, &fakeMachine{view: stacksdk.MachineView{HasMemory: true, MemoryPercent: 40}})
	res := proposeWatch(t, s, `{"label":"CPU","source":"@core","read":"machine","field":"cpu_percent","op":"below","value":10}`)
	if !res.IsError || !strings.Contains(res.Text, "not in the answer") {
		t.Errorf("a number that cannot be read is not 0%% busy: %+v", res)
	}
}

func TestProposeWatch_AWatchOnASourceShowsTheNumberNow(t *testing.T) {
	s, _, _, _, _ := watchedStackWithoutWatch(t)
	res := proposeWatch(t, s, `{"label":"Disk used","source":"nas","read":"usage","field":"used","op":"above","value":80}`)
	if res.IsError || res.Card.Kind != WatchCardKind {
		t.Fatalf("%+v", res)
	}
	var card watchDraftCard
	_ = json.Unmarshal(res.Card.Data, &card)
	if card.Now != "50" || card.Watch.Every != 900 {
		t.Errorf("the value now and the default period: %+v", card)
	}
}

func TestProposeWatch_ASourceKeptForPanelsOnlyIsNotReadForAChat(t *testing.T) {
	s, _, _, _, _ := watchedStackWithoutWatch(t)
	call(t, s, http.MethodPut, RouteSources, `{"name":"nas","url":"http://127.0.0.1:1","panels_only":true,"reads":[`+usedRead+`]}`)
	res := proposeWatch(t, s, `{"label":"Disk used","source":"nas","read":"usage","field":"used","op":"above","value":80}`)
	if !res.IsError || !strings.Contains(res.Text, "panels only") {
		t.Errorf("the dry run would hand a value to the model: %+v", res)
	}
}

func TestProposeWatch_IsOfferedOnlyWhenSomethingCanBeWatchedAndStaysShort(t *testing.T) {
	plain, _ := startedStack(t)
	if tools, _ := plain.ListTools(t.Context()); slices.Contains(toolNames(tools), ProposeWatchTool) {
		t.Error("nothing to watch: no tool, no bytes on every request")
	}
	s, _, _, _ := startedWithMachine(t, &fakeMachine{view: diskView(84)})
	tools, _ := s.ListTools(t.Context())
	var tool *stacksdk.DynamicTool
	for i := range tools {
		if tools[i].Name == ProposeWatchTool {
			tool = &tools[i]
		}
	}
	if tool == nil {
		t.Fatalf("this computer can be watched: %v", toolNames(tools))
	}
	if size := len(tool.Description) + len(tool.Schema); len(tool.Description) > stacksdk.MaxDynamicToolDescription || size > 1800 {
		t.Errorf("the tool costs bytes on every request: description %d + schema %d", len(tool.Description), len(tool.Schema))
	}
	if !strings.Contains(tool.Description, "bytes") || !strings.Contains(tool.Description, "percent") || !strings.Contains(tool.Description, "not saved") {
		t.Errorf("the description names the units and says nothing is saved: %s", tool.Description)
	}
}

// watchedStackWithoutWatch is a started stack with a source "nas" (its number is 50), a connector and a clock, and no watch saved.
func watchedStackWithoutWatch(t *testing.T) (*Stack, *mcpHost, *fakeNotify, *atomic.Value, *time.Time) {
	t.Helper()
	ts, n, _ := numberServer(t)
	s, h := startedStack(t)
	f := &fakeNotify{channels: []string{"telegram"}}
	s.w.notify = f
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	if status, out := call(t, s, http.MethodPost, RouteSources, `{"name":"nas","url":"`+ts.URL+`","reads":[`+usedRead+`]}`); status != http.StatusCreated {
		t.Fatalf("source: %d %v", status, out)
	}
	return s, h, f, n, &now
}

// A wrong source, read or path is answered with the ones there are, so the next call can be right.
func TestProposeWatch_AWrongNameIsAnsweredWithTheOnesThereAre(t *testing.T) {
	s, _, _, _, _ := watchedStackWithoutWatch(t)
	good := `{"label":"Disk used","source":"nas","read":"usage","field":"used","op":"above","value":80}`
	for wrong, want := range map[string]string{`"nas"`: "there are: nas", `"usage"`: "there are: usage", `"used"`: "there are: used"} {
		if res := proposeWatch(t, s, strings.Replace(good, wrong, `"nope"`, 1)); !res.IsError || !strings.Contains(res.Text, want) {
			t.Errorf("%s: want %q in %+v", wrong, want, res)
		}
	}
}
