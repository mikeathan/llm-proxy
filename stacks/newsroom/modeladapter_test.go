package newsroom

import (
	"context"
	"testing"

	"llm-proxy-stacks/sdk"
)

type recordingModel struct{ got []stacksdk.ModelRequest }

func (m *recordingModel) Complete(_ context.Context, req stacksdk.ModelRequest) (stacksdk.ModelResponse, error) {
	m.got = append(m.got, req)
	return stacksdk.ModelResponse{Text: "{}"}, nil
}

// The watch analysis is parsed as one JSON object, so its call says so and a local model is held to JSON (it answered the same question with
// 6,000 characters of explanation, or thought for the whole timeout, before). An edition's call is not marked.
func TestModelAdapter_OnlyTheAnalysisAsksForJSON(t *testing.T) {
	inner := &recordingModel{}
	if _, err := (modelAdapter{m: inner, json: true}).Complete(context.Background(), "sys", "user"); err != nil {
		t.Fatal(err)
	}
	if _, err := (modelAdapter{m: inner}).Complete(context.Background(), "sys", "user"); err != nil {
		t.Fatal(err)
	}
	if len(inner.got) != 2 || !inner.got[0].JSON || inner.got[1].JSON {
		t.Errorf("requests = %+v, want JSON set on the first only", inner.got)
	}
}
