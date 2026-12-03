package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/sdk"
)

// A panel's buttons (ADR-0099). A button is one MCP tool with fixed arguments, and up to two values the owner types at the press
// (panels.Input). Pressing it is a step-up route: the passphrase, entered shortly before, is the owner's approval of that exact call, so a
// button may call a tool of a server that asks first. Nothing presses a button but the owner: no refresh, schedule or model tool runs one.
const (
	RoutePanelAction = "/admin/api/panels/action"
	// pressEvery is the shortest time between two presses of one button.
	pressEvery = 5 * time.Second
	// pressTimeout bounds one press.
	pressTimeout = 30 * time.Second
	// maxPressText bounds the answer a press shows.
	maxPressText = 300
)

// pressFloor remembers when each button was last pressed. It holds one entry per button of a saved panel, so it is bounded by the panels'
// own bounds, and it is cut back when a panel is saved or removed (forget).
type pressFloor struct {
	mu   sync.Mutex
	last map[string]time.Time
}

func newPressFloor() *pressFloor { return &pressFloor{last: map[string]time.Time{}} }

// take says a press of key may run now, and if so records it.
func (f *pressFloor) take(key string, now time.Time) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if at, ok := f.last[key]; ok && now.Sub(at) < pressEvery {
		return false
	}
	f.last[key] = now
	return true
}

// forget drops the presses of panels no longer saved.
func (f *pressFloor) forget(keep []panels.Panel) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for key := range f.last {
		id, _, _ := strings.Cut(key, "\x00")
		if !slices.ContainsFunc(keep, func(p panels.Panel) bool { return p.ID == id }) {
			delete(f.last, key)
		}
	}
}

// pressKey is one button's key: the panel's id (which never holds a NUL) and the button's place.
func pressKey(id string, at int) string { return fmt.Sprintf("%s\x00%d", id, at) }

// actable is the names a button may call: tools of the MCP servers offered now. A guide and an HTTP source read are not buttons.
func actable(data []stacksdk.DynamicTool) map[string]bool {
	names := map[string]bool{}
	for _, tl := range data {
		if mcpclient.IsToolName(tl.Name) {
			names[tl.Name] = true
		}
	}
	return names
}

// pressBody names one button: the panel's id and the button's place, and the values the owner typed when the button asks for some.
type pressBody struct {
	ID     string         `json:"id"`
	Action int            `json:"action"`
	Values map[string]any `json:"values,omitempty"`
}

// pressAnswer is what a press shows the owner: whether the tool did it, and the start of its answer as plain text.
type pressAnswer struct {
	OK   bool   `json:"ok"`
	Text string `json:"text"`
}

// panelsPress runs one button of a saved panel, once. The tool is checked against what the stack offers now (a server switched off, or a tool
// switched off since the save, is refused), the press is kept in the agent record, and the panel is read afresh on its next look.
func (s *Stack) panelsPress(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	var b pressBody
	if len(req.Body) > maxBody || json.Unmarshal(req.Body, &b) != nil {
		return failure(http.StatusBadRequest, "the request must name a panel and a button")
	}
	set := s.w.settings(ctx)
	if set.PanelsOff {
		return failure(http.StatusServiceUnavailable, errPanelsOff.Message)
	}
	at := slices.IndexFunc(set.Panels, func(p panels.Panel) bool { return p.ID == b.ID })
	if at < 0 || b.Action < 0 || b.Action >= len(set.Panels[at].Actions) {
		return failure(http.StatusNotFound, "no such button")
	}
	a := set.Panels[at].Actions[b.Action]
	data := dataTools(t, set)
	if !actable(data)[a.Tool] {
		return failure(http.StatusConflict, "the button's tool is not offered now: its server is off, not connected, or the tool is switched off")
	}
	// The typed values are checked before the press is counted, so a value refused does not make the owner wait.
	args, err := a.CallArgs(b.Values, schemaOf(data, a.Tool))
	if err != nil {
		return failure(http.StatusBadRequest, strings.TrimPrefix(err.Error(), panels.ErrInvalid.Error()+": "))
	}
	if !t.presses.take(pressKey(b.ID, b.Action), s.now()) {
		return failure(http.StatusTooManyRequests, "the button was pressed a moment ago; wait a few seconds")
	}
	s.recordPress(ctx, set, b.ID, a.Tool)
	ctx, cancel := context.WithTimeout(ctx, pressTimeout)
	defer cancel()
	res, err := s.CallDynamic(ctx, a.Tool, args)
	t.views.stale(b.ID)
	return ok(pressAnswerOf(res, err))
}

func pressAnswerOf(res stacksdk.ToolResult, err error) pressAnswer {
	if err != nil {
		var coded *stacksdk.Error
		if errors.As(err, &coded) {
			return pressAnswer{Text: panelsCut(stacksdk.CleanText(coded.Message, maxPressText*2), maxPressText)}
		}
		return pressAnswer{Text: "the tool could not be called"}
	}
	return pressAnswer{OK: !res.IsError, Text: panelsCut(stacksdk.CleanText(res.Text, maxPressText*4), maxPressText)}
}

// recordPress keeps a press in the agent record, as a chat's approval is kept: the tool's name and the panel's id, never the arguments. The
// record is off when the owner switched the activity record off.
func (s *Stack) recordPress(ctx context.Context, set settings, panel, tool string) {
	if set.ActivityOff || s.w.store.dir == nil {
		return
	}
	s.w.update(ctx, func(r *Record, now time.Time) *stacksdk.Alert {
		addEvent(r, Event{At: now, Kind: KindPanelAction, Tool: tool, Detail: "panel " + panel})
		return nil
	})
}
