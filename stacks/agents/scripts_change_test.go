package agents

import (
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"

	"llm-proxy-stacks/sdk"
)

func TestScriptsChange_StartsABuildFromTheSavedCode(t *testing.T) {
	s, _, fs := startedWithScript(t)
	_, saved := saveScript(t, s)
	id := saved["id"].(string)
	status, card := call(t, s, http.MethodPost, RouteScriptsChange, `{"id":"`+id+`","change":"in GB"}`)
	if status != http.StatusOK || card["build"] != "b1" || card["replaces"] != id || card["source"] != "router" || card["read"] != "summary" || card["title"] != "Sum of values" {
		t.Fatalf("card: %d %v", status, card)
	}
	got := fs.started[0]
	if got.Previous != "print(1)" || got.Request != "sum v. Change: in GB" || !strings.Contains(string(got.Input), "ads_blocked_today") {
		t.Errorf("the builder is told %+v", got)
	}
	if _, ok := s.toolsNow().held.get("b1"); !ok {
		t.Error("what the save needs is not held")
	}
	if _, out := call(t, s, http.MethodGet, RouteScripts, ""); out["scripts"].([]any)[0].(map[string]any)["code"] != "print(1)" {
		t.Error("a change saves nothing")
	}
}

func TestScriptsChange_Refusals(t *testing.T) {
	s, _, _ := startedWithScript(t)
	_, saved := saveScript(t, s)
	id := saved["id"].(string)
	for body, want := range map[string]int{
		`{"id":"nope","change":"x"}`:      http.StatusNotFound,
		`{"id":"` + id + `","change":""}`: http.StatusBadRequest,
		`{"change":"x"}`:                  http.StatusBadRequest,
		`{"id":"` + id + `","change":"` + strings.Repeat("a", maxScriptChange+1) + `"}`: http.StatusBadRequest,
	} {
		if status, out := call(t, s, http.MethodPost, RouteScriptsChange, body); status != want {
			t.Errorf("%.40s: %d %v, want %d", body, status, out, want)
		}
	}
	call(t, s, http.MethodDelete, RouteSources+"?name=router", "")
	if status, out := call(t, s, http.MethodPost, RouteScriptsChange, `{"id":"`+id+`","change":"x"}`); status != http.StatusConflict {
		t.Errorf("a source that is gone: %d %v", status, out)
	}
}

func TestChangedRequest_KeepsTheChangeWholeWithinTheBound(t *testing.T) {
	got := changedRequest(strings.Repeat("é", 600), strings.Repeat("x", maxScriptChange))
	if n := utf8.RuneCountInString(got); n > stacksdk.MaxScriptRequestRunes || !strings.HasSuffix(got, strings.Repeat("x", maxScriptChange)) {
		t.Errorf("%d characters", n)
	}
}
