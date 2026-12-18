package agents

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"llm-proxy-stacks/sdk"
)

// fakeMachine is the Machine port with a view the test changes.
type fakeMachine struct {
	mu   sync.Mutex
	view stacksdk.MachineView
	err  error
}

func (f *fakeMachine) Now(context.Context) (stacksdk.MachineView, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.view, f.err
}

func (f *fakeMachine) set(v stacksdk.MachineView) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.view = v
}

func diskView(used float64) stacksdk.MachineView {
	return stacksdk.MachineView{HasCPU: true, CPUPercent: 0, HasMemory: true, MemoryPercent: 61.5,
		Disks: []stacksdk.MachineDisk{{Name: stacksdk.MachineDiskSystem, UsedPercent: used, FreeGB: 16, TotalGB: 100}}}
}

func startedWithMachine(t *testing.T, m stacksdk.Machine) (*Stack, *mcpHost, *fakeNotify, *time.Time) {
	t.Helper()
	h := newMCPHost()
	host := h.host()
	host.Machine = m
	s := New()
	if err := s.Start(t.Context(), host); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop(context.Background()) })
	f := &fakeNotify{channels: []string{"telegram"}}
	s.w.notify = f
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	return s, h, f, &now
}

const diskWatch = `{"id":"disk","label":"System disk","source":"@core","read":"machine","field":"disks.system.used_percent","op":"above","value":80,"every":300,"enabled":true}`

func TestMachineRead_TheAnswerHasTheSharedKeysAndNoNameButTheTwoFixedOnes(t *testing.T) {
	s, _, _, _ := startedWithMachine(t, &fakeMachine{view: diskView(84)})
	res, err := s.callTool(t.Context(), "machine", nil, callHow{})
	if err != nil || res.IsError {
		t.Fatalf("%v %+v", err, res)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(res.Text), &got); err != nil {
		t.Fatal(err)
	}
	for k := range got {
		if !slices.Contains(stacksdk.MachineAnswerKeys, k) {
			t.Errorf("key %q is not in the shared contract %v", k, stacksdk.MachineAnswerKeys)
		}
	}
	if v, ok := got["cpu_percent"]; !ok || v.(float64) != 0 {
		t.Errorf("a known 0%% CPU is a number, not a missing value: %v", got)
	}
	system := got["disks"].(map[string]any)["system"].(map[string]any)
	for k := range system {
		if !slices.Contains(stacksdk.MachineAnswerDiskKeys, k) {
			t.Errorf("disk key %q is not in the shared contract", k)
		}
	}
	if _, ok := got["disks"].(map[string]any)["home"]; ok {
		t.Error("a volume the core did not give is absent")
	}
}

func TestMachineRead_AnUnknownReadingIsLeftOutNeverZero(t *testing.T) {
	s, _, _, _ := startedWithMachine(t, &fakeMachine{view: stacksdk.MachineView{HasMemory: true, MemoryPercent: 40}})
	res, _ := s.callTool(t.Context(), "machine", nil, callHow{})
	if strings.Contains(res.Text, "cpu_percent") || strings.Contains(res.Text, "disks") || !strings.Contains(res.Text, "memory_percent") {
		t.Errorf("only what was read: %s", res.Text)
	}
}

func TestMachineRead_AFailureIsAFixedSentence(t *testing.T) {
	s, _, _, _ := startedWithMachine(t, &fakeMachine{err: stacksdk.Errorf(stacksdk.CodeUnavailable, "this computer's use could not be read")})
	res, err := s.callTool(t.Context(), "machine", nil, callHow{})
	if err != nil || !res.IsError || res.Text != msgMachineUnread {
		t.Errorf("%v %+v", err, res)
	}
}

func TestMachineRead_WithoutThePortThereIsNothingToRead(t *testing.T) {
	s, _ := startedStack(t)
	if _, err := s.callTool(t.Context(), "machine", nil, callHow{}); err == nil {
		t.Error("without the port there is nothing to read")
	}
}

func TestMachineRead_APanelPieceCanReadItAlongsideASource(t *testing.T) {
	ts, _ := jsonServer(t, `{"ads_blocked_today":1234}`)
	s, _, _, _ := startedWithMachine(t, &fakeMachine{view: diskView(84)})
	call(t, s, http.MethodPost, RouteSources, `{"name":"pihole","url":"`+ts.URL+`","reads":[`+summaryRead+`]}`)
	res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(`{"title":"This computer","pieces":[{"kind":"number","title":"System disk","tool":"machine","path":"disks.system.used_percent","unit":"%"}]}`))
	if err != nil || res.IsError || res.Card.Kind != PanelCardKind {
		t.Fatalf("%v %+v", err, res)
	}
}

func TestMachineRead_AloneItDoesNotOfferProposePanel(t *testing.T) {
	s, _, _, _ := startedWithMachine(t, &fakeMachine{view: diskView(84)})
	tools, _ := s.ListTools(t.Context())
	if names := toolNames(tools); slices.Contains(names, ProposePanelTool) || slices.Contains(names, "machine") {
		t.Errorf("a core read alone offers no tool to the chat: %v", names)
	}
}

func TestMachineWatch_SaysACrossingOnceInTheOwnersWords(t *testing.T) {
	m := &fakeMachine{view: diskView(50)}
	s, _, f, now := startedWithMachine(t, m)
	if status, out := call(t, s, http.MethodPost, RouteValueWatches, diskWatch); status != http.StatusCreated {
		t.Fatalf("%d %v", status, out)
	}
	s.checkValueWatches(t.Context())
	if len(f.texts()) != 0 {
		t.Fatalf("under the line: %v", f.texts())
	}
	m.set(diskView(91))
	advance(s, now, 6*time.Minute)
	advance(s, now, 6*time.Minute)
	if got := f.texts(); len(got) != 1 || got[0] != "telegram: System disk: 91 is above 80." {
		t.Fatalf("one message in the owner's label and numbers: %v", got)
	}
}

func TestMachineWatch_ItKeepsWatchingWhenHTTPSourcesAreOff(t *testing.T) {
	m := &fakeMachine{view: diskView(50)}
	s, h, f, now := startedWithMachine(t, m)
	call(t, s, http.MethodPost, RouteValueWatches, diskWatch)
	h.set("sources_off", "true")
	m.set(diskView(95))
	advance(s, now, 6*time.Minute)
	advance(s, now, 6*time.Minute)
	if len(f.texts()) != 1 {
		t.Errorf("switching HTTP sources off must not silence a disk alert: %v", f.texts())
	}
}

// A volume the core did not report (a home on the system disk, an unreadable one) is not a disk at 0%: a "below" watch must not fire on it.
func TestMachineWatch_AMissingValueIsNeverZero(t *testing.T) {
	m := &fakeMachine{view: diskView(50)}
	s, _, f, now := startedWithMachine(t, m)
	body := strings.NewReplacer(`"op":"above"`, `"op":"below"`, `"value":80`, `"value":10`, "system", "home").Replace(diskWatch)
	if status, out := call(t, s, http.MethodPost, RouteValueWatches, body); status != http.StatusCreated {
		t.Fatalf("%d %v", status, out)
	}
	for range 3 {
		advance(s, now, 6*time.Minute)
	}
	got := f.texts()
	if len(got) != 1 || !strings.Contains(got[0], "could not read") || strings.Contains(got[0], "below") {
		t.Errorf("the watch says once that it is blind, and never fires 'below 10' on a missing value: %v", got)
	}
}

func TestMachineWatch_IsCheckedWhenSaved(t *testing.T) {
	s, _, _, _ := startedWithMachine(t, &fakeMachine{view: diskView(50)})
	for name, body := range map[string]string{
		"a field the answer never has": strings.Replace(diskWatch, "disks.system.used_percent", "disks.system.path", 1),
		"a path not in the language":   strings.Replace(diskWatch, "disks.system.used_percent", "disks..", 1),
		"a core read not watchable":    strings.Replace(diskWatch, `"read":"machine"`, `"read":"weather"`, 1),
		"an unknown core read":         strings.Replace(diskWatch, `"read":"machine"`, `"read":"nope"`, 1),
	} {
		if status, _ := call(t, s, http.MethodPost, RouteValueWatches, body); status != http.StatusBadRequest {
			t.Errorf("%s: %d", name, status)
		}
	}
	plain, _ := startedStack(t)
	if status, _ := call(t, plain, http.MethodPost, RouteValueWatches, diskWatch); status != http.StatusBadRequest {
		t.Errorf("without the port a machine watch is refused: %d", status)
	}
}
