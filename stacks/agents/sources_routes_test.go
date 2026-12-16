package agents

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

// A test says what address it asked, with the date places filled, and how large the answer was; an answer over the chat's bound can still be
// picked from, because only the owner's screen reads it (plan panels-redesign-and-read-explorer, B2).
func TestSourcesTest_SaysTheAddressAskedAndKeepsALargeAnswerPickable(t *testing.T) {
	days := make([]string, 7)
	for i := range days {
		days[i] = fmt.Sprintf(`{"calendarDate":"2026-12-%02d","totalSteps":%d,"note":%q}`, 10+i, 1000*i, strings.Repeat("x", 12*1024))
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("[" + strings.Join(days, ",") + "]"))
	}))
	t.Cleanup(ts.Close)
	s, _ := startedStack(t)

	status, out := call(t, s, http.MethodPost, RouteSourcesTest, `{"name":"garmin","url":"`+ts.URL+`","read":"week","reads":[{"name":"week","path":"/daily?start={date:-6}&end={date:today}"}]}`)
	if status != http.StatusOK || out["ok"] != true {
		t.Fatalf("test: %d %v", status, out["problem"])
	}
	if asked, _ := out["asked"].(string); !regexp.MustCompile(`^/daily\?start=\d{4}-\d{2}-\d{2}&end=\d{4}-\d{2}-\d{2}$`).MatchString(asked) {
		t.Errorf("asked = %q, want the path with its dates filled", asked)
	}
	if size, _ := out["size"].(float64); size < 7*12*1024 {
		t.Errorf("size = %v, want the answer's size in bytes", out["size"])
	}
	if list, _ := out["answer"].([]any); len(list) != 7 {
		t.Errorf("answer = %d items, want the whole list to pick from", len(list))
	}
}
