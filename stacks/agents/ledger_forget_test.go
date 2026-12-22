package agents

import (
	"net/http"
	"testing"
)

func forget(t *testing.T, s *Stack, kind, name string) int {
	t.Helper()
	status, _ := call(t, s, http.MethodDelete, RouteChanges+"?kind="+kind+"&name="+name, "")
	return status
}

func TestForgetRemoved_AWidgetGoesWithItsCode(t *testing.T) {
	s, _, _ := startedWithWidget(t)
	saveWidget(t, s, `{"build":"b1","title":"Calculator"}`)
	if status := forget(t, s, "panel", "calculator"); status != http.StatusConflict {
		t.Fatalf("a saved widget: %d", status)
	}
	if status, out := call(t, s, http.MethodDelete, RoutePanels+"?id=calculator", ""); status >= 300 {
		t.Fatalf("remove: %d %v", status, out)
	}
	if keptCodes(t, s) != 1 {
		t.Fatal("a removed widget can come back")
	}
	if status := forget(t, s, "panel", "calculator"); status != http.StatusNoContent {
		t.Fatalf("forget: %d", status)
	}
	if keptCodes(t, s) != 0 {
		t.Error("its code is still kept")
	}
	if _, out := call(t, s, http.MethodGet, RouteChanges, ""); jsonText(out) == "" || len(changesNamed(out, "calculator")) != 0 {
		t.Errorf("changes = %v", out)
	}
	if status := forget(t, s, "panel", "calculator"); status != http.StatusNotFound {
		t.Errorf("twice: %d", status)
	}
	if status := forget(t, s, "secret", "x"); status != http.StatusBadRequest {
		t.Errorf("an unknown kind: %d", status)
	}
}

func changesNamed(out map[string]any, name string) (got []any) {
	for _, c := range out["changes"].([]any) {
		if c.(map[string]any)["name"] == name {
			got = append(got, c)
		}
	}
	return got
}

func TestForgetRemoved_AScriptLeavesTheShelfToo(t *testing.T) {
	s, _, _ := startedWithScript(t)
	_, saved := saveScript(t, s)
	id := saved["id"].(string)
	call(t, s, http.MethodDelete, RouteScripts+"?id="+id, "")
	if status := forget(t, s, "script", id); status != http.StatusNoContent {
		t.Fatalf("forget: %d", status)
	}
	if status, _ := call(t, s, http.MethodPost, RouteScriptsRestore, `{"id":"`+id+`"}`); status != http.StatusNotFound {
		t.Errorf("restore: %d", status)
	}
}
