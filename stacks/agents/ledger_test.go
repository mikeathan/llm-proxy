package agents

import (
	"net/http"
	"strings"
	"testing"
)

func changeNames(t *testing.T, s *Stack) []map[string]any {
	t.Helper()
	_, out := call(t, s, http.MethodGet, RouteChanges, "")
	list, _ := out["changes"].([]any)
	var res []map[string]any
	for _, c := range list {
		res = append(res, c.(map[string]any))
	}
	return res
}

func TestLedger_UndoAnAddedSourceRemovesIt(t *testing.T) {
	ts, _ := jsonServer(t, "{}")
	s, h := startedStack(t)
	call(t, s, http.MethodPost, RouteSources, `{"name":"a","url":"`+ts.URL+`","reads":[`+summaryRead+`]}`)
	got := changeNames(t, s)
	if len(got) != 1 || got[0]["action"] != "added" || got[0]["kind"] != "source" || got[0]["name"] != "a" || got[0]["undoable"] != true {
		t.Fatalf("ledger: %v", got)
	}
	status, out := call(t, s, http.MethodPost, RouteUndo, "")
	if status != http.StatusOK || !strings.Contains(out["undone"].(string), "removed") {
		t.Fatalf("undo: %d %v", status, out)
	}
	if strings.Contains(h.doc(), `"name":"a"`) {
		t.Errorf("the source is gone: %s", h.doc())
	}
	if len(changeNames(t, s)) != 0 {
		t.Error("an undone entry leaves the ledger")
	}
	if status, _ := call(t, s, http.MethodPost, RouteUndo, ""); status != http.StatusNotFound {
		t.Errorf("nothing left to undo: %d", status)
	}
}

func TestLedger_UndoAChangeKeepsTheCurrentKey(t *testing.T) {
	ts, _ := jsonServer(t, "{}")
	s, h := startedStack(t)
	call(t, s, http.MethodPost, RouteSources, `{"name":"a","url":"`+ts.URL+`","auth_kind":"bearer","secret":"k1","reads":[`+summaryRead+`]}`)
	call(t, s, http.MethodPut, RouteSources, `{"name":"a","url":"`+ts.URL+`","auth_kind":"bearer","reads":[`+summaryRead+`,{"name":"more","path":"/more"}]}`)
	status, out := call(t, s, http.MethodPost, RouteUndo, "")
	if status != http.StatusOK || out["note"] != "" {
		t.Fatalf("undo: %d %v", status, out)
	}
	doc := h.doc()
	if strings.Contains(doc, "more") || !strings.Contains(doc, "sealed[sources]:k1") {
		t.Errorf("the reads are put back and the key stays: %s", doc)
	}
}

func TestLedger_NeverHoldsAKeyAndARemovedSourceAsksForItAgain(t *testing.T) {
	ts, _ := jsonServer(t, "{}")
	s, h := startedStack(t)
	call(t, s, http.MethodPost, RouteSources, `{"name":"a","url":"`+ts.URL+`","auth_kind":"bearer","secret":"k1","reads":[`+summaryRead+`]}`)
	call(t, s, http.MethodDelete, RouteSources+"?name=a", "")
	if f := string(h.files[LedgerFile]); strings.Contains(f, "sealed") || strings.Contains(f, "k1") {
		t.Fatalf("the ledger holds no key: %s", f)
	}
	status, out := call(t, s, http.MethodPost, RouteUndo, "")
	if status != http.StatusOK || !strings.Contains(out["note"].(string), "Type the sign-in value again") {
		t.Fatalf("undo: %d %v", status, out)
	}
	if strings.Contains(h.doc(), "sealed[sources]") {
		t.Error("the removed key is gone for good")
	}
	if got := changeNames(t, s); len(got) != 1 || got[0]["action"] != "added" {
		t.Errorf("the add that came before is next: %v", got)
	}
}

func TestLedger_RefusesWhenTheItemChangedSince(t *testing.T) {
	ts, _ := jsonServer(t, "{}")
	s, h := startedStack(t)
	call(t, s, http.MethodPost, RouteSources, `{"name":"a","url":"`+ts.URL+`","reads":[`+summaryRead+`]}`)
	// A change the ledger did not see (the settings file edited by hand) must not be overwritten by an undo.
	h.set("http_sources", `[{"name":"a","url":"`+ts.URL+`","enabled":true,"reads":[{"name":"x","path":"/x"}]}]`)
	status, out := call(t, s, http.MethodPost, RouteUndo, "")
	if status != http.StatusConflict || !strings.Contains(out["error"].(string), "changed after that") {
		t.Fatalf("undo: %d %v", status, out)
	}
	if !strings.Contains(h.doc(), `"name":"x"`) {
		t.Error("nothing was overwritten")
	}
}

func TestLedger_PanelsUndoToo(t *testing.T) {
	ts, _ := jsonServer(t, `{"values":[{"value":3}]}`)
	s, h := startedStack(t)
	call(t, s, http.MethodPost, RouteSources, `{"name":"pihole","url":"`+ts.URL+`","reads":[`+summaryRead+`]}`)
	if status, out := call(t, s, http.MethodPost, RoutePanels, panelBody); status != http.StatusCreated {
		t.Fatalf("add panel: %d %v", status, out)
	}
	call(t, s, http.MethodDelete, RoutePanels+"?id=ads", "")
	status, out := call(t, s, http.MethodPost, RouteUndo, "")
	if status != http.StatusOK || !strings.Contains(out["undone"].(string), "added back") || !strings.Contains(h.doc(), `"id":"ads"`) {
		t.Fatalf("undo a removed panel: %d %v %s", status, out, h.doc())
	}
}

func TestLedger_IsBounded(t *testing.T) {
	ts, _ := jsonServer(t, "{}")
	s, _ := startedStack(t)
	for i := 0; i < maxChanges+5; i++ {
		name := "s" + string(rune('a'+i%26)) + string(rune('a'+i/26))
		call(t, s, http.MethodPost, RouteSources, `{"name":"`+name+`","url":"`+ts.URL+`","reads":[`+summaryRead+`]}`)
	}
	if n := len(changeNames(t, s)); n != maxChanges {
		t.Errorf("the ledger keeps the newest %d: %d", maxChanges, n)
	}
}

func TestTrust_TheListsCarryTheFindings(t *testing.T) {
	s, _ := startedStack(t)
	call(t, s, http.MethodPost, RouteSources, `{"name":"a","url":"http://api.example.com","reads":[{"name":"restart","path":"/api/restart"}]}`)
	_, out := call(t, s, http.MethodGet, RouteSources, "")
	first := out["sources"].([]any)[0].(map[string]any)
	if f, _ := first["findings"].([]any); len(f) != 2 {
		t.Errorf("a saved source shows what the check found: %v", first)
	}
	status, out := call(t, s, http.MethodPost, RouteSourcesTest, `{"name":"a"}`)
	if status != http.StatusOK {
		t.Fatalf("test: %d %v", status, out)
	}
}

func TestLedger_RoutesAreClassified(t *testing.T) {
	var gotUndo, gotList bool
	for _, r := range New().Manifest().Routes {
		switch {
		case r.Path == RouteUndo && r.Method == http.MethodPost:
			gotUndo = r.Access == "step_up"
		case r.Path == RouteChanges && r.Method == http.MethodGet:
			gotList = true
		}
	}
	if !gotUndo || !gotList {
		t.Errorf("undo is step-up and the list is a plain read: %v %v", gotUndo, gotList)
	}
}
