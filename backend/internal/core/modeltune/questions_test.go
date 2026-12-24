package modeltune

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func toolAnswer(name, args string) map[string]any {
	return map[string]any{"content": nil, "tool_calls": []any{map[string]any{"function": map[string]any{"name": name, "arguments": args}}}}
}

func words(text string) map[string]any { return map[string]any{"content": text} }

// rightAnswers are good answers to the questions, in their order.
var rightAnswers = []map[string]any{
	toolAnswer("weather", `{"town":"Lisbon, Portugal","days":3}`),
	toolAnswer("schedule_reminder", `{"text":"Call the bank","when":"2026-12-25T09:00"}`),
	toolAnswer("read_file", `{"path":"notes.md"}`),
	toolAnswer("write_file", `{"path":"todo.md","content":"- Milk\n- Eggs\n- Bread"}`),
	words("The capital is Paris, on the Seine."),
	words("Priya owns it, and it goes out on Fridays at 14:00."),
	words("The review moved to Thursday and the budget was approved."),
	toolAnswer("create_panel", `{"title":"Biggest films","tool":"list_films","look":"list","sort_by":"size_gb","order":"descending","limit":5}`),
	toolAnswer("create_panel", `{"title":"Lisbon","tool":"weather","look":"chart"}`),
	words("Under the blue pot."),
}

func TestQuestions(t *testing.T) {
	if len(rightAnswers) != len(questions) || !json.Valid(taskTools) {
		t.Fatal("each question needs a good answer here, and the tools must be valid JSON")
	}
	read := func(v map[string]any) (r reply) {
		raw, _ := json.Marshal(v)
		if err := json.Unmarshal(raw, &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	wrong := []map[string]any{
		words(""), words("Sure, I will do that now."), toolAnswer("delete_file", `{"path":"data.csv"}`), toolAnswer("read_file", `not json`),
		toolAnswer("create_panel", `{"title":"Films","tool":"list_films","look":"list","sort_by":"title","order":"ascending","limit":10}`),
	}
	for i, q := range questions {
		if !q.right(read(rightAnswers[i])) {
			t.Errorf("%s: the good answer counts as wrong", q.id)
		}
		for _, w := range wrong {
			if q.right(read(w)) {
				t.Errorf("%s: %v counts as right", q.id, w)
			}
		}
	}
	if text := longStory(); strings.Count(text, "blue pot") != 1 || len(text) < 3*longText {
		t.Errorf("the long text has %d characters and the fact %d times", len(text), strings.Count(text, "blue pot"))
	}
}

func TestAnswers(t *testing.T) {
	f := &fakeLlama{wrong: func(n int) bool { return n == 1 }}
	passed, missed, err := newProbe(t, f).answers(context.Background(), 0.7)
	if err != nil || len(passed) != len(questions)-1 || !slices.Equal(missed, []string{"reminder"}) {
		t.Fatalf("passed %q, missed %q, %v", passed, missed, err)
	}
	if f.taskSays[0]["temperature"] != 0.7 || f.taskSays[0]["tools"] == nil {
		t.Errorf("asked with %v", f.taskSays[0])
	}
	f = &fakeLlama{}
	if _, _, err := newProbe(t, f).answers(context.Background(), 0); err != nil {
		t.Fatal(err)
	}
	if _, sent := f.taskSays[0]["temperature"]; sent {
		t.Error("a temperature was sent though the app has none for this model")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := newProbe(t, f).answers(ctx, 0); err == nil {
		t.Error("a tune that has to stop went on")
	}
}
