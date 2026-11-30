package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"llm-proxy/models"
)

func previewScope(h *NetauditHandlers, body string) (int, map[string]any) {
	req := httptest.NewRequest(http.MethodPost, "/admin/api/netaudit/scope/preview", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.PreviewScope(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestPreviewScope_SaysWhatAddingABlockWouldDoAndChangesNothing(t *testing.T) {
	h, store := scopeHandlers(models.NetauditConfig{ScanRanges: []string{"192.168.1.0/24"}})
	code, out := previewScope(h, `{"add":"10.0.0.0/24"}`)
	if code != http.StatusOK || out["widens"] != true || out["refused"] != nil {
		t.Fatalf("code %d, %v", code, out)
	}
	added := out["added"].([]any)[0].(map[string]any)
	if added["cidr"] != "10.0.0.0/24" || added["hosts"].(float64) != 254 {
		t.Fatalf("added = %v", added)
	}
	if got := out["ranges"].([]any); len(got) != 1 || got[0] != "192.168.1.0/24" {
		t.Fatalf("ranges now = %v", got)
	}
	if len(store.cfg.ScanRanges) != 1 {
		t.Fatalf("a preview stored something: %v", store.cfg.ScanRanges)
	}
}

func TestPreviewScope_ASingleAddressIsNotRoundedUp(t *testing.T) {
	h, _ := scopeHandlers(models.NetauditConfig{})
	_, out := previewScope(h, `{"add":"10.0.0.5"}`)
	if added := out["added"].([]any)[0].(map[string]any); added["cidr"] != "10.0.0.5/32" || added["hosts"].(float64) != 1 {
		t.Fatalf("added = %v", added)
	}
}

func TestPreviewScope_WhatCannotBeAddedIsSaidNotOffered(t *testing.T) {
	h, _ := scopeHandlers(models.NetauditConfig{})
	for _, bad := range []string{"8.8.8.8", "0.0.0.0/0", "not a target", ""} {
		code, out := previewScope(h, `{"add":"`+bad+`"}`)
		if code != http.StatusOK || out["refused"] == nil || out["widens"] == true {
			t.Errorf("%q: code %d, %v", bad, code, out)
		}
	}
}

func TestPreviewScope_ABlockAlreadyHeldWidensNothing(t *testing.T) {
	h, _ := scopeHandlers(models.NetauditConfig{ScanRanges: []string{"192.168.1.0/24"}})
	_, out := previewScope(h, `{"add":"192.168.1.7"}`)
	if out["widens"] == true || len(out["added"].([]any)) != 0 {
		t.Fatalf("%v", out)
	}
}
