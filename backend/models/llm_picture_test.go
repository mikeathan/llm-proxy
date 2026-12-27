package models

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestChatRequest_APictureIsAPartOfTheLastUserMessageAlone(t *testing.T) {
	r := ChatRequest{Model: "m", Stream: true, Messages: []Message{{Role: SystemRole, Content: "s"}, {Role: UserRole, Content: "first"}, {Role: AssistantRole, Content: "a"}, {Role: UserRole, Content: "last"}}}
	type plain ChatRequest
	was, _ := json.Marshal(plain(r))
	if now, err := json.Marshal(r); err != nil || string(now) != string(was) {
		t.Errorf("without a picture the request changed: %s, %v", now, err)
	}
	r.Picture = "data:image/jpeg;base64,AAAA"
	got, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	const part = `{"role":"user","content":[{"type":"text","text":"last"},{"type":"image_url","image_url":{"url":"data:image/jpeg;base64,AAAA"}}]}`
	for _, want := range []string{`"model":"m"`, `"stream":true`, `{"role":"system","content":"s"},{"role":"user","content":"first"}`, part} {
		if !strings.Contains(string(got), want) {
			t.Errorf("%s lacks %s", got, want)
		}
	}
	if strings.Count(string(got), `"messages"`) != 1 || strings.Contains(string(got), "thinking_budget_tokens") {
		t.Errorf("sent %s", got)
	}
	r.ThinkingBudgetTokens = 500
	if got, _ := json.Marshal(r); !strings.Contains(string(got), `"thinking_budget_tokens":500`) {
		t.Errorf("the budget is lost: %s", got)
	}
	r.ThinkingOff = true
	if got, _ := json.Marshal(r); strings.Count(string(got), `"thinking_budget_tokens":0`) != 1 || strings.Contains(string(got), "500") {
		t.Errorf("thinking is not off: %s", got)
	}
}
