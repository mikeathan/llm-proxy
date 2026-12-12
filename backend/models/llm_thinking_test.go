package models

import (
	"encoding/json"
	"strings"
	"testing"
)

// llama.cpp reads "thinking_budget_tokens": 0 as "end the thinking at once", and a model whose chat template has no
// enable_thinking switch (LFM2.5) thinks whatever the template kwargs say: vertex 2026-12-10 and 11, 25 one-shot calls
// reasoned for the whole 180 s (22,000 characters, no answer). The field is omitted when zero, so "off" needs its own flag.
func TestChatRequest_ThinkingOffSendsAnExplicitZeroBudget(t *testing.T) {
	off, err := json.Marshal(ChatRequest{Model: "m", ThinkingOff: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(off), `"thinking_budget_tokens":0`) {
		t.Errorf("thinking off must send an explicit zero budget, got %s", off)
	}
	unset, _ := json.Marshal(ChatRequest{Model: "m"})
	if strings.Contains(string(unset), "thinking_budget_tokens") {
		t.Errorf("an unset budget must stay off the wire, got %s", unset)
	}
	budgeted, _ := json.Marshal(ChatRequest{Model: "m", ThinkingBudgetTokens: 300})
	if !strings.Contains(string(budgeted), `"thinking_budget_tokens":300`) {
		t.Errorf("a budget must still be sent, got %s", budgeted)
	}
	if strings.Contains(string(off), "ThinkingOff") || strings.Contains(string(off), `"model":"m"`) == false {
		t.Errorf("the flag must not leak and the other fields must survive, got %s", off)
	}
}
