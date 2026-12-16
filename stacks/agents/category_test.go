package agents

import (
	"net/http"
	"strings"
	"testing"
)

// The owner's category is saved and shown with the source, and a known service brings its own (Garmin is health).
func TestSources_KeepTheirCategory(t *testing.T) {
	ts, _ := jsonServer(t, `{"ads_blocked_today":1234}`)
	s, _ := startedStack(t)
	status, out := call(t, s, http.MethodPost, RouteSources, `{"name":"pihole","url":"`+ts.URL+`","category":"network","reads":[`+summaryRead+`]}`)
	if status != http.StatusCreated || out["category"] != "network" {
		t.Fatalf("add: %d %v", status, out)
	}
	if status, out := call(t, s, http.MethodPost, RouteSources, `{"name":"bad","url":"`+ts.URL+`","category":"sports","reads":[`+summaryRead+`]}`); status != http.StatusBadRequest {
		t.Errorf("an unknown category was saved: %d %v", status, out)
	}
	_, list := call(t, s, http.MethodGet, RouteSources, "")
	if got := mustJSON(list["sources"]); !strings.Contains(got, `"category":"network"`) {
		t.Errorf("the list lost the category: %s", got)
	}
	for _, p := range presetViews() {
		if p.ID == "garmin" && p.Entry.Category != "health" {
			t.Errorf("Garmin's preset category is %q", p.Entry.Category)
		}
	}
}
