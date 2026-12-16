package agents

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// brokenGarmin is the entry vertex held after core's copy dropped the exchange sign-in's token path and scheme (2026-12-16): it fails
// Validate, so it is failing and no tool or panel list names it.
const brokenGarmin = `[{"name":"garmin","url":"https://personal.connectapi.garmin.com","enabled":true,"auth":{"kind":"exchange","sealed":"x"},` +
	`"panels_only":true,"reads":[{"name":"today","path":"/usersummary-service/v2/dailysummaries?startDate={date:today}"}]}]`

func descriptionOf(t *testing.T, s *Stack, name string) string {
	t.Helper()
	tools, _ := s.ListTools(t.Context())
	for _, tl := range tools {
		if tl.Name == name {
			return tl.Description
		}
	}
	return ""
}

// check_setup says why a source fails, in the check's own words, not a generic guess the model cannot act on.
func TestCheckSetup_SaysWhyASourceFails(t *testing.T) {
	s, h := startedStack(t)
	h.set("http_sources", strings.Replace(brokenGarmin, `"panels_only":true,`, "", 1))
	res, _ := s.CallDynamic(t.Context(), CheckSetupTool, json.RawMessage(`{"kind":"source","name":"garmin"}`))
	var d map[string]any
	if err := json.Unmarshal([]byte(res.Text), &d); err != nil {
		t.Fatalf("%v: %s", err, res.Text)
	}
	if problem, _ := d["problem"].(string); d["status"] != statusFailed || !strings.Contains(problem, "the scheme is the word") {
		t.Fatalf("a failing source does not say why: %s", res.Text)
	}
	svcs, _ := s.Services(t.Context())
	for _, sv := range svcs {
		if sv.Name == "garmin" && !strings.Contains(sv.Problem, "the scheme is the word") {
			t.Errorf("the capability panel's problem is a guess: %q", sv.Problem)
		}
	}
}

// A source kept for panels only is named as such before the model tries anything: in check_setup's list, its description and its detail (which
// points the owner at the source's own Add a panel), and in propose_panel's description. A draft of it is refused with that pointer even
// when the source is failing (and so in no panel's list).
func TestPanelsOnly_TheChatKnowsBeforeItTries(t *testing.T) {
	ts, _ := jsonServer(t, `{"ads_blocked_today":1234}`)
	s, h := startedStack(t)
	if status, out := call(t, s, http.MethodPost, RouteSources, `{"name":"pihole","url":"`+ts.URL+`","panels_only":true,"reads":[`+summaryRead+`]}`); status != http.StatusCreated {
		t.Fatalf("add: %d %v", status, out)
	}
	// A source the chat may read, so propose_panel is offered at all (as on vertex, beside jellyfin and portainer).
	if status, out := call(t, s, http.MethodPost, RouteSources, `{"name":"other","url":"`+ts.URL+`","reads":[`+summaryRead+`]}`); status != http.StatusCreated {
		t.Fatalf("add: %d %v", status, out)
	}
	list, _ := s.CallDynamic(t.Context(), CheckSetupTool, nil)
	if !strings.Contains(list.Text, `"name":"pihole","status":"not_read_yet","panels_only":true`) {
		t.Errorf("check_setup's list does not mark the source panels-only: %s", list.Text)
	}
	if d := descriptionOf(t, s, CheckSetupTool); !strings.Contains(d, "source pihole (panels only)") {
		t.Errorf("check_setup's description does not mark it: %s", d)
	}
	detail, _ := s.CallDynamic(t.Context(), CheckSetupTool, json.RawMessage(`{"kind":"source","name":"pihole"}`))
	if !strings.Contains(detail.Text, "Add a panel") || strings.Contains(detail.Text, "propose_source") {
		t.Errorf("check_setup's detail offers a chat fix for a panels-only source: %s", detail.Text)
	}
	if d := descriptionOf(t, s, ProposePanelTool); !strings.Contains(d, "Never draft pihole: panels only.") {
		t.Errorf("propose_panel's description does not name the panels-only source: %s", d)
	}

	h.set("http_sources", brokenGarmin)
	draft, _ := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(`{"title":"Garmin","pieces":[{"kind":"text","title":"Today","tool":"source__garmin","args":{"read":"today"}}]}`))
	if !draft.IsError || !strings.Contains(draft.Text, "Add a panel") {
		t.Errorf("a draft of a failing panels-only source is not pointed at Add a panel: %s", draft.Text)
	}
}
