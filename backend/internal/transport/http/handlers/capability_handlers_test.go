package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"llm-proxy/internal/core/capabilities"
	"llm-proxy/models"
)

func panelRequest(t *testing.T, h *CapabilityHandlers, query string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.Get(rec, httptest.NewRequest(http.MethodGet, "/admin/api/capabilities"+query, nil))
	return rec
}

func TestCapabilityHandlerAsksForTheWorkspacesFactsAndServesThePanel(t *testing.T) {
	var asked string
	h := NewCapabilityHandlers(func(_ context.Context, ws, _ string) (capabilities.Facts, error) {
		asked = ws
		return capabilities.Facts{Workspace: ws, Visible: map[string]bool{models.ToolHostCheck: true, models.ToolFileRead: true}}, nil
	}, func(string) bool { return true })
	rec := panelRequest(t, h, "?workspace=workspace-1")
	if rec.Code != http.StatusOK || asked != "workspace-1" {
		t.Fatalf("code %d, asked %q", rec.Code, asked)
	}
	var p capabilities.Panel
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || len(p.Areas) != 4 || p.Areas[0].ID != capabilities.AreaBuild || p.Areas[2].ID != "computer" {
		t.Fatalf("panel = %+v, err %v", p, err)
	}
	if p.Areas[1].Summary != "workspace-1 only" {
		t.Fatalf("summary = %q", p.Areas[1].Summary)
	}
}

func TestCapabilityHandlerRefusesABadWorkspaceAndReportsAFailure(t *testing.T) {
	h := NewCapabilityHandlers(func(context.Context, string, string) (capabilities.Facts, error) {
		return capabilities.Facts{}, errors.New("boom")
	}, func(string) bool { return true })
	for _, q := range []string{"", "?workspace=", "?workspace=../x"} {
		if rec := panelRequest(t, h, q); rec.Code != http.StatusBadRequest {
			t.Errorf("%q: code %d, want 400", q, rec.Code)
		}
	}
	if rec := panelRequest(t, h, "?workspace=ws"); rec.Code != http.StatusInternalServerError {
		t.Fatalf("code %d, want 500", rec.Code)
	}
}

// The conversation's agent profile reaches the facts; one that is not shaped like an id is refused.
func TestCapabilityHandlerPassesTheAgentProfile(t *testing.T) {
	var got string
	h := NewCapabilityHandlers(func(_ context.Context, _, profile string) (capabilities.Facts, error) {
		got = profile
		return capabilities.Facts{}, nil
	}, func(string) bool { return true })
	if rec := panelRequest(t, h, "?workspace=ws&profile=operator"); rec.Code != http.StatusOK || got != "operator" {
		t.Fatalf("code %d, profile %q, want 200 and operator", rec.Code, got)
	}
	if rec := panelRequest(t, h, "?workspace=ws&profile=../x"); rec.Code != http.StatusBadRequest {
		t.Errorf("code %d, want 400", rec.Code)
	}
}

func TestCapabilityHandlerAnUnknownWorkspaceIsNotFoundAndGathersNothing(t *testing.T) {
	gathered := false
	h := NewCapabilityHandlers(func(context.Context, string, string) (capabilities.Facts, error) {
		gathered = true
		return capabilities.Facts{}, errors.New("must not be asked")
	}, func(ws string) bool { return ws == "known" })
	if rec := panelRequest(t, h, "?workspace=ghost"); rec.Code != http.StatusNotFound || gathered {
		t.Fatalf("code %d, gathered %v, want 404 and nothing gathered", rec.Code, gathered)
	}
}
