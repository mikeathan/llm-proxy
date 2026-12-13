package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"llm-proxy/internal/core/proxy"
	"llm-proxy/models"
)

const draftReply = "Goal: fetch the price page.\n1. Fetch it.\nDone when: prices.md is written."

func postDraft(f reviewFixture, session string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/admin/api/conversation/sessions/ws/"+session+"/automation-draft", nil)
	req.SetPathValue("workspace", "ws")
	req.SetPathValue("session", session)
	rr := httptest.NewRecorder()
	f.handler.DraftAutomation(rr, req)
	return rr
}

func writeToolChat(t *testing.T, f reviewFixture) {
	t.Helper()
	history := []proxy.Message{
		{Role: proxy.UserRole, Content: "every morning fetch the price page"},
		{Role: proxy.AssistantRole, ToolCalls: []models.ToolCall{{ID: "1", Type: "function", Function: models.FunctionCall{Name: models.ToolNetworkFetch, Arguments: `{"url":"https://example.com"}`}}}},
		{Role: proxy.ToolRole, ToolCallID: "1", Content: "prices"},
		{Role: proxy.AssistantRole, Content: "Fetched."},
	}
	if err := f.service.PersistenceMgr.WriteSession("ws", &models.AssistantSession{ID: "conv_tools", WorkspaceID: "ws", History: history}); err != nil {
		t.Fatal(err)
	}
}

func TestDraftAutomation_ReturnsADraftAndWritesNothing(t *testing.T) {
	f := newReviewFixture(t, draftReply, nil)
	writeToolChat(t, f)
	rr := postDraft(f, "conv_tools")
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rr.Code, rr.Body.String())
	}
	var got automationDraftResponse
	if err := json.NewDecoder(rr.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.TaskContent != draftReply || got.SuggestedTrigger != "daily" || got.NetworkGrant != models.NetworkScopeInherit {
		t.Errorf("draft = %+v", got)
	}
	if len(got.AllowedTools) != 1 || got.AllowedTools[0] != models.ToolNetworkFetch {
		t.Errorf("allowed = %v", got.AllowedTools)
	}
	if cfg, _ := f.service.PersistenceMgr.ReadConfig("ws"); cfg != nil && len(cfg.Automations) != 0 {
		t.Errorf("a draft saved an automation: %+v", cfg.Automations)
	}
}

func TestDraftAutomation_RefusesWhatItCannotDraft(t *testing.T) {
	t.Run("a chat with no tool work", func(t *testing.T) {
		f := newReviewFixture(t, draftReply, nil)
		if rr := postDraft(f, "conv_1"); rr.Code != http.StatusUnprocessableEntity || f.client.Calls != 0 {
			t.Errorf("status = %d, calls = %d; want 422 and no model call", rr.Code, f.client.Calls)
		}
	})
	t.Run("a chat whose last turn failed", func(t *testing.T) {
		f := newReviewFixture(t, draftReply, nil)
		writeToolChat(t, f)
		sess, _ := f.service.PersistenceMgr.ReadSession("ws", "conv_tools")
		sess.History = append(sess.History, proxy.Message{Role: proxy.AssistantRole, Error: "model unavailable"})
		if err := f.service.PersistenceMgr.WriteSession("ws", sess); err != nil {
			t.Fatal(err)
		}
		if rr := postDraft(f, "conv_tools"); rr.Code != http.StatusUnprocessableEntity || f.client.Calls != 0 || !strings.Contains(rr.Body.String(), "failed") {
			t.Errorf("status = %d, calls = %d: %s", rr.Code, f.client.Calls, rr.Body.String())
		}
	})
	t.Run("unknown conversation", func(t *testing.T) {
		f := newReviewFixture(t, draftReply, nil)
		if rr := postDraft(f, "nope"); rr.Code != http.StatusNotFound {
			t.Errorf("status = %d", rr.Code)
		}
	})
	t.Run("the model fails", func(t *testing.T) {
		f := newReviewFixture(t, "", errors.New("down"))
		writeToolChat(t, f)
		if rr := postDraft(f, "conv_tools"); rr.Code != http.StatusBadGateway || !strings.Contains(rr.Body.String(), "could not draft") {
			t.Errorf("status = %d: %s", rr.Code, rr.Body.String())
		}
	})
}
